// nome-driver, the Java arm: `--stage=rows` AND NOTHING ELSE.
//
// THE JAVA PORT OF `driver.cs`'S ROWS STAGE, kind for kind and integer for
// integer. A row corpus needs only the `Port` and the generated modules on
// top of it, so what is written by hand here is argument parsing, reading
// stdin, and splitting a string of decimals -- `driver.go` has the argument
// for every layout. The document stages are `render-java`'s (D953, D954).
//
// IT MUST STAY A SIBLING OF `driver.cs`. `bb driverrows` compares the arms
// with `cmp`, so a kind this arm does not know is refused rather than
// answered empty.
package com._3sln.nome;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.PrintStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

public class Driver {
    static void die(String msg) {
        System.err.println("driver: " + msg);
        System.exit(2);
    }

    // UTF-8 the way the other three arms spell it: a surrogate or an
    // out-of-range code point is U+FFFD, never Java's `?`.
    static byte[] utf8(String s) {
        ByteArrayOutputStream o = new ByteArrayOutputStream();
        int i = 0;
        while (i < s.length()) {
            int cp = s.codePointAt(i);
            i += Character.charCount(cp);
            if (cp >= 0xD800 && cp <= 0xDFFF) cp = 0xFFFD;
            if (cp < 0x80) {
                o.write(cp);
            } else if (cp < 0x800) {
                o.write(0xC0 | (cp >> 6));
                o.write(0x80 | (cp & 0x3F));
            } else if (cp < 0x10000) {
                o.write(0xE0 | (cp >> 12));
                o.write(0x80 | ((cp >> 6) & 0x3F));
                o.write(0x80 | (cp & 0x3F));
            } else {
                o.write(0xF0 | (cp >> 18));
                o.write(0x80 | ((cp >> 12) & 0x3F));
                o.write(0x80 | ((cp >> 6) & 0x3F));
                o.write(0x80 | (cp & 0x3F));
            }
        }
        return o.toByteArray();
    }

    static String fromUtf8(byte[] b) {
        return new String(b, StandardCharsets.UTF_8);
    }

    static void appendCp(StringBuilder sb, int cp) {
        if (cp < 0 || cp > 0x10FFFF || (cp >= 0xD800 && cp <= 0xDFFF)) cp = 0xFFFD;
        sb.appendCodePoint(cp);
    }

    // Whitespace-separated fields, empty ones dropped -- C#'s
    // `Split(null, RemoveEmptyEntries)`.
    static List<String> fields(String s) {
        List<String> out = new ArrayList<>();
        int i = 0, n = s.length();
        while (i < n) {
            while (i < n && Character.isWhitespace(s.charAt(i))) i++;
            int j = i;
            while (j < n && !Character.isWhitespace(s.charAt(j))) j++;
            if (j > i) out.add(s.substring(i, j));
            i = j;
        }
        return out;
    }

    static Port.Cells cellsOf(String text) {
        Port.Cells c = Port.newCells();
        for (String f : fields(text)) {
            int n = 0;
            try {
                n = Integer.parseInt(f);
            } catch (NumberFormatException e) {
                die("the bundle held something that is not an integer: " + f);
            }
            Port.cellsPush(c, n);
        }
        return c;
    }

    // The `nth` field of a case section as its cells: `nfields` then
    // `len cells...` per field.
    static List<Integer> caseCells(Port.Cells c, int nth) {
        int n = Port.cellsAt(c, 0);
        List<Integer> outv = new ArrayList<>();
        if (nth >= n) return outv;
        int i = 1;
        for (int f = 0; f < n; f++) {
            int span = Port.cellsAt(c, i);
            if (f == nth) {
                for (int j = 0; j < span; j++) {
                    outv.add(Port.cellsAt(c, i + 1 + j));
                }
                return outv;
            }
            i += 1 + span;
        }
        return outv;
    }

    static String caseField(Port.Cells c, int nth) {
        List<Integer> cells = caseCells(c, nth);
        byte[] b = new byte[cells.size()];
        for (int i = 0; i < cells.size(); i++) b[i] = (byte) (int) cells.get(i);
        return fromUtf8(b);
    }

    static void buildRegistry(Port.Cells reg, Port.Cells text, String spec) {
        for (String line : spec.split("\n", -1)) {
            if (line.length() == 0) continue;
            int t = line.indexOf('\t');
            String name = t < 0 ? line : line.substring(0, t);
            String token = t < 0 ? "" : line.substring(t + 1);
            byte[] nb = utf8(name);
            byte[] tb = nb;
            int tat = 0, tlen = -1;
            if (token.length() > 0) {
                byte[] kb = utf8(token);
                tb = new byte[nb.length + kb.length];
                System.arraycopy(nb, 0, tb, 0, nb.length);
                System.arraycopy(kb, 0, tb, nb.length, kb.length);
                tat = nb.length;
                tlen = kb.length;
            }
            Registry.register(reg, text, tb, 0, nb.length, tat, tlen);
        }
    }

    static void pushRunes(Port.Cells text, String s) {
        s.codePoints().forEach(cp -> Port.cellsPush(text, cp));
    }

    static void annotRegistryRow(Port.Cells outv, Port.Cells c) {
        String spec = caseField(c, 0);
        Port.Cells text = Port.newCells();
        Port.Cells reg = Port.newCells();
        buildRegistry(reg, text, spec);
        Port.Cells w = Port.newCells();
        Annot.writeRegistry(w, reg, text);
        Port.cellsPush(outv, 1);
        pushText(outv, runeText(w, 0, Port.cellsLen(w)));
    }

    static void annotReadBackRow(Port.Cells outv, Port.Cells c) {
        String comment = caseField(c, 0);
        Port.Cells text = Port.newCells();
        Port.Cells reg = Port.newCells();
        Port.Cells tmp = Port.newCells();
        int at = Port.cellsLen(text);
        pushRunes(text, comment);
        int span = Port.cellsLen(text) - at;
        Annot.readRegistry(reg, tmp, text,
            Annot.payloadAt(text, at, span), Annot.payloadLen(span));
        Port.Cells w = Port.newCells();
        Annot.writeRegistry(w, reg, text);
        Port.cellsPush(outv, 1);
        pushText(outv, runeText(w, 0, Port.cellsLen(w)));
    }

    static String attrName(Port.Cells attrs, Port.Cells text, int a) {
        return runeText(text, Dom.attrAt(attrs, a, Dom.afName()),
            Dom.attrAt(attrs, a, Dom.afNameSpan()));
    }

    static String attrValue(Port.Cells attrs, Port.Cells text, int a) {
        return runeText(text, Dom.attrAt(attrs, a, Dom.afValue()),
            Dom.attrAt(attrs, a, Dom.afValueSpan()));
    }

    static int byIdIn(Port.Cells nodes, Port.Cells attrs,
                      Port.Cells text, String want) {
        int n = Port.cellsLen(nodes) / Dom.nodeStride();
        for (int el = 0; el < n; el++) {
            if (Dom.nodeAt(nodes, el, Dom.nfKind()) != Dom.nkElement()) continue;
            for (int a = Dom.nodeAt(nodes, el, Dom.nfAttrs()); a >= 0;
                 a = Dom.attrAt(attrs, a, Dom.afNext())) {
                if (!attrName(attrs, text, a).equals("id")) continue;
                if (attrValue(attrs, text, a).equals(want)) return el;
            }
        }
        return -1;
    }

    static String decisionName(int v) {
        if (v == Annot.xdUntouched()) return "untouched";
        if (v == Annot.xdRun()) return "run";
        if (v == Annot.xdStale()) return "stale";
        if (v == Annot.xdSkip()) return "skip";
        return "?";
    }

    static final class AnnotWorld {
        Port.Cells nodes, attrs, text, reg, was;
        int root;
    }

    static AnnotWorld annotSetup(String html, String spec) {
        AnnotWorld w = new AnnotWorld();
        w.nodes = Port.newCells();
        w.attrs = Port.newCells();
        w.text = Port.newCells();
        w.root = Tree.build(utf8(html), w.nodes, w.attrs, w.text,
            Port.newCells(), Port.newCells(),
            Port.newCells(), Port.newCells());
        w.reg = Port.newCells();
        buildRegistry(w.reg, w.text, spec);
        w.was = Port.newCells();
        int rc = Annot.firstRegistry(w.nodes, w.text, w.root);
        if (rc >= 0) {
            int at = Annot.commentAt(w.nodes, rc);
            int span = Annot.commentLen(w.nodes, rc);
            Annot.readRegistry(w.was, Port.newCells(), w.text,
                Annot.payloadAt(w.text, at, span), Annot.payloadLen(span));
        }
        return w;
    }

    static String annotIdOf(AnnotWorld w, int el) {
        if (el < 0) return "";
        for (int a = Dom.nodeAt(w.nodes, el, Dom.nfAttrs()); a >= 0;
             a = Dom.attrAt(w.attrs, a, Dom.afNext())) {
            if (!attrName(w.attrs, w.text, a).equals("id")) continue;
            return attrValue(w.attrs, w.text, a);
        }
        return "";
    }

    static void annotPendingRow(Port.Cells outv, Port.Cells c) {
        String html = caseField(c, 0);
        String spec = caseField(c, 1);
        String from = caseField(c, 2);
        AnnotWorld w = annotSetup(html, spec);
        if (from.isEmpty()) {
            Port.cellsPush(outv, 1);
            Port.cellsPush(outv, 1);
            pushText(outv, annotIdOf(w, Expand.nextPending(
                w.reg, w.was, w.nodes, w.text, w.root)));
            return;
        }
        int pel = byIdIn(w.nodes, w.attrs, w.text, from);
        if (pel < 0) {
            Port.cellsPush(outv, 0);
            Port.cellsPush(outv, 1);
            pushText(outv, "");
            return;
        }
        Port.cellsPush(outv, 1);
        Port.cellsPush(outv, 1);
        pushText(outv, annotIdOf(w, Expand.outermostPending(
            w.reg, w.was, w.nodes, w.text, pel)));
    }

    static void annotBatchRow(Port.Cells outv, Port.Cells c) {
        String html = caseField(c, 0);
        String spec = caseField(c, 1);
        AnnotWorld w = annotSetup(html, spec);
        Port.Cells batch = Port.newCells();
        Expand.xdBatch(batch, w.reg, w.was, w.nodes, w.text, w.root);
        int bn = Port.cellsLen(batch);
        Port.cellsPush(outv, 1);
        Port.cellsPush(outv, bn);
        for (int i = 0; i < bn; i++) pushText(outv, annotIdOf(w, Port.cellsAt(batch, i)));
    }

    static void annotDecideRow(Port.Cells outv, Port.Cells c) {
        String html = caseField(c, 0);
        String spec = caseField(c, 1);
        String id = caseField(c, 2);
        AnnotWorld w = annotSetup(html, spec);
        int el = byIdIn(w.nodes, w.attrs, w.text, id);
        if (el < 0) {
            Port.cellsPush(outv, 0);
            Port.cellsPush(outv, 1);
            pushText(outv, "");
            return;
        }
        Port.cellsPush(outv, 1);
        Port.cellsPush(outv, 1);
        pushText(outv, decisionName(Annot.decide(w.reg, w.was, w.nodes, w.text, el)));
    }

    static void annotPayloadRow(Port.Cells outv, Port.Cells c) {
        String input = caseField(c, 0);
        Port.Cells text = Port.newCells();
        int at = Port.cellsLen(text);
        pushRunes(text, input);
        int span = Port.cellsLen(text) - at;
        Port.Cells w = Port.newCells();
        int enc = Annot.writePayload(w, text, at, span, 0);
        String written = runeText(w, 0, Port.cellsLen(w));

        int wat = Port.cellsLen(text);
        pushRunes(text, written);
        int wspan = Port.cellsLen(text) - wat;
        Port.Cells back = Port.newCells();
        int ok = Annot.readPayload(back, text, wat, wspan);

        Port.cellsPush(outv, enc);
        Port.cellsPush(outv, ok);
        Port.cellsPush(outv, 2);
        pushText(outv, written);
        pushText(outv, ok == 1 ? runeText(back, 0, Port.cellsLen(back)) : "");
    }

    // An arena run as text -- CODE POINTS.
    static String runeText(Port.Cells c, int at, int span) {
        StringBuilder sb = new StringBuilder();
        for (int i = at; i < at + span; i++) appendCp(sb, Port.cellsAt(c, i));
        return sb.toString();
    }

    static void pushText(Port.Cells c, String s) {
        byte[] b = utf8(s);
        Port.cellsPush(c, b.length);
        for (byte by : b) Port.cellsPush(c, by & 0xff);
    }

    // ------------------------------------------------------------- the rows

    interface Between { int at(Port.Cells text, int at); }
    interface Count { int of(Port.Cells text); }

    static void boundaryRow(Port.Cells outv, Port.Cells c,
                            Between between, Count count) {
        List<Integer> cps = caseCells(c, 0);
        Port.Cells text = Port.newCells();
        for (int cp : cps) Port.cellsPush(text, cp);
        Port.cellsPush(outv, count == null ? -1 : count.of(text));
        Port.cellsPush(outv, cps.size() + 1);
        for (int i = -1; i < cps.size(); i++) Port.cellsPush(outv, between.at(text, i));
    }

    static void normalizeRow(Port.Cells outv, Port.Cells c) {
        Port.Cells inp = Port.newCells();
        Port.Cells buf = Port.newCells();
        Port.Cells tmp = Port.newCells();
        Port.cellsPush(outv, 20);
        for (int col = 0; col < 5; col++) {
            List<Integer> cps = caseCells(c, col);
            for (int form = 0; form < 4; form++) {
                Port.cellsDrop(inp, 0);
                for (int cp : cps) Port.cellsPush(inp, cp);
                if (form == 0) Normalize.nzNfc(inp, buf, tmp);
                else if (form == 1) Normalize.nzNfd(inp, buf, tmp);
                else if (form == 2) Normalize.nzNfkc(inp, buf, tmp);
                else Normalize.nzNfkd(inp, buf, tmp);
                int n = Port.cellsLen(buf);
                Port.cellsPush(outv, n);
                for (int i = 0; i < n; i++) Port.cellsPush(outv, Port.cellsAt(buf, i));
            }
        }
    }

    static String bytesText(Port.Cells c, int at, int span) {
        if (span <= 0) return "";
        byte[] b = new byte[span];
        for (int i = 0; i < span; i++) b[i] = (byte) Port.cellsAt(c, at + i);
        return fromUtf8(b);
    }

    static void urlRow(Port.Cells outv, Port.Cells c) {
        Port.Cells o = Port.newCells();
        Port.Cells recs = Port.newCells();
        Port.Cells tmp = Port.newCells();
        Port.Cells inp = Port.newCells();
        Port.Cells i1 = Port.newCells();
        Port.Cells i2 = Port.newCells();
        Port.Cells i3 = Port.newCells();
        Port.Cells i4 = Port.newCells();
        Port.Cells i5 = Port.newCells();
        java.util.function.BiFunction<String, Integer, Integer> parse = (src, bas) -> {
            int at = Port.cellsLen(inp);
            byte[] b = utf8(src);
            int k = Url.clean(inp, b, 0, b.length);
            return Url.parse(o, recs, tmp, inp, at, at + k, bas, i1, i2, i3, i4, i5);
        };
        interface Text { String of(int r, int atF, int spanF); }
        Text text = (r, atF, spanF) -> bytesText(o,
            Url.field(recs, r, atF), Url.field(recs, r, spanF));

        String input = caseField(c, 0);
        int bas2 = -1;
        int nf = Port.cellsAt(c, 0);
        if (nf > 1) {
            bas2 = parse.apply(caseField(c, 1), -1);
            if (Url.field(recs, bas2, Url.ufValid()) == 0) {
                Port.cellsPush(outv, -1);
                Port.cellsPush(outv, 0);
                Port.cellsPush(outv, -1);
                Port.cellsPush(outv, 0);
                return;
            }
        }
        int got = parse.apply(input, bas2);
        if (Url.field(recs, got, Url.ufValid()) != 1) {
            Port.cellsPush(outv, 0);
            Port.cellsPush(outv,
                Url.field(recs, got, Url.ufReason()) == Url.rsIdna() ? 1 : 0);
            Port.cellsPush(outv, -1);
            Port.cellsPush(outv, 0);
            return;
        }
        Port.Cells sink = Port.newCells();
        Url.serialize(sink, o, recs, got);
        Port.cellsPush(outv, 1);
        Port.cellsPush(outv, 0);
        Port.cellsPush(outv, Url.field(recs, got, Url.ufPort()));
        Port.cellsPush(outv, 8);
        pushText(outv, text.of(got, Url.ufSchemeAt(), Url.ufSchemeSpan()));
        pushText(outv, text.of(got, Url.ufUserAt(), Url.ufUserSpan()));
        pushText(outv, text.of(got, Url.ufPassAt(), Url.ufPassSpan()));
        pushText(outv, text.of(got, Url.ufHostAt(), Url.ufHostSpan()));
        pushText(outv, text.of(got, Url.ufPathAt(), Url.ufPathSpan()));
        pushText(outv, text.of(got, Url.ufQueryAt(), Url.ufQuerySpan()));
        pushText(outv, text.of(got, Url.ufFragAt(), Url.ufFragSpan()));
        pushText(outv, bytesText(sink, 0, Port.cellsLen(sink)));
    }

    // THE HOST SPELLS THE NAME AND KIN OWNS THE CODE -- D518's division.
    static int bidiClass(String name) {
        switch (name) {
            case "L": return Bidi.bcL();
            case "R": return Bidi.bcR();
            case "AL": return Bidi.bcAl();
            case "EN": return Bidi.bcEn();
            case "ES": return Bidi.bcEs();
            case "ET": return Bidi.bcEt();
            case "AN": return Bidi.bcAn();
            case "CS": return Bidi.bcCs();
            case "NSM": return Bidi.bcNsm();
            case "BN": return Bidi.bcBn();
            case "B": return Bidi.bcB();
            case "S": return Bidi.bcS();
            case "WS": return Bidi.bcWs();
            case "ON": return Bidi.bcOn();
            case "LRE": return Bidi.bcLre();
            case "LRO": return Bidi.bcLro();
            case "RLE": return Bidi.bcRle();
            case "RLO": return Bidi.bcRlo();
            case "PDF": return Bidi.bcPdf();
            case "LRI": return Bidi.bcLri();
            case "RLI": return Bidi.bcRli();
            case "FSI": return Bidi.bcFsi();
            case "PDI": return Bidi.bcPdi();
        }
        die("unknown bidi class " + name);
        return -1;
    }

    static void bidiRow(Port.Cells outv, Port.Cells c, boolean chars) {
        List<Integer> classes = new ArrayList<>();
        Port.Cells cps = Port.newCells();
        if (chars) {
            for (int cp : caseCells(c, 0)) {
                Port.cellsPush(cps, cp);
                classes.add(Bidi.bcClass(cp));
            }
        } else {
            for (String w : fields(caseField(c, 0))) classes.add(bidiClass(w));
        }
        int n = classes.size();
        Port.Cells types = Port.newCells();
        for (int t : classes) Port.cellsPush(types, t);
        int para = caseCells(c, 1).get(0);
        if (para < 0) para = Bidi.bdParagraphLevel(types, 0, n);
        Port.Cells levels = Port.newCells();
        for (int i = 0; i < n; i++) Port.cellsPush(levels, para);
        Bidi.bdResolve(types, levels, Port.newCells(), Port.newCells(),
            Port.newCells(), Port.newCells(), Port.newCells(), cps, para);
        List<Integer> vis = new ArrayList<>();
        Port.Cells subLevels = Port.newCells();
        Port.cellsPush(outv, para);
        Port.cellsPush(outv, n);
        for (int i = 0; i < n; i++) {
            if (Bidi.bcRemovedByX9(classes.get(i)) == 1) {
                Port.cellsPush(outv, -1);
                continue;
            }
            int v = Port.cellsAt(levels, i);
            Port.cellsPush(outv, v);
            Port.cellsPush(subLevels, v);
            vis.add(i);
        }
        Port.Cells order = Port.newCells();
        int cnt = Bidi.bdReorder(subLevels, order, 0, vis.size());
        Port.cellsPush(outv, cnt);
        for (int i = 0; i < cnt; i++) Port.cellsPush(outv, vis.get(Port.cellsAt(order, i)));
    }

    static int wmTerm(String name) {
        switch (name) {
            case "block-size": return Wm.lgBlockSize();
            case "inline-size": return Wm.lgInlineSize();
            case "block-start": return Wm.lgBlockStart();
            case "block-end": return Wm.lgBlockEnd();
            case "inline-start": return Wm.lgInlineStart();
            case "inline-end": return Wm.lgInlineEnd();
            case "over": return Wm.lgOver();
            case "under": return Wm.lgUnder();
            case "line-left": return Wm.lgLineLeft();
            case "line-right": return Wm.lgLineRight();
        }
        die("unknown writing-mode term " + name);
        return -1;
    }

    static int wmMode(String name) {
        switch (name) {
            case "horizontal-tb": return Wm.wmHorizontalTb();
            case "vertical-rl": return Wm.wmVerticalRl();
            case "sideways-rl": return Wm.wmSidewaysRl();
            case "vertical-lr": return Wm.wmVerticalLr();
            case "sideways-lr": return Wm.wmSidewaysLr();
        }
        die("unknown writing mode " + name);
        return -1;
    }

    static int wmDir(String name) {
        return name.equals("rtl") ? Wm.wmRtl() : Wm.wmLtr();
    }

    static void wmRow(Port.Cells outv, Port.Cells c) {
        String term = caseField(c, 0);
        String mode = caseField(c, 1);
        String dir = caseField(c, 2);
        int t = wmTerm(term), m = wmMode(mode), d = wmDir(dir);
        int code = Wm.wmPhysical(t, m, d);
        Port.cellsPush(outv, code);
        if (t < Wm.lgBlockStart()) {
            Port.cellsPush(outv, -1);
        } else {
            int lines = t >= Wm.lgOver() ? 1 : 0;
            int back = Wm.wmLogical(code, m, d, lines);
            Port.cellsPush(outv, back == t ? 1 : 0);
        }
        Port.cellsPush(outv, Wm.wmVertical(m));
    }

    static void logicalRow(Port.Cells outv, Port.Cells c) {
        String prop = caseField(c, 0);
        String mode = caseField(c, 1);
        String dir = caseField(c, 2);
        byte[] pb = utf8(prop);
        int row = Logical.lgFind(pb, 0, pb.length);
        if (row < 0) {
            Port.cellsPush(outv, 0);
            Port.cellsPush(outv, 0);
            return;
        }
        int m = wmMode(mode), d = wmDir(dir);
        int at = Logical.lgPhysicalName(row, m, d);
        int n = Logical.lgPhysicalLen(row, m, d);
        Port.cellsPush(outv, 1);
        Port.cellsPush(outv, 1);
        Port.cellsPush(outv, n);
        for (int i = 0; i < n; i++) Port.cellsPush(outv, Logical.lgNameByte(at + i));
    }

    static void docurlRow(Port.Cells outv, Port.Cells c) {
        String html = caseField(c, 0);
        String cfg = caseField(c, 1);
        Port.Cells nodes = Port.newCells();
        Port.Cells attrs = Port.newCells();
        Port.Cells text = Port.newCells();
        int root = Tree.build(utf8(html), nodes, attrs, text,
            Port.newCells(), Port.newCells(),
            Port.newCells(), Port.newCells());
        Port.Cells o = Port.newCells();
        Port.Cells recs = Port.newCells();
        Port.Cells tmp = Port.newCells();
        Port.Cells inp = Port.newCells();
        Port.Cells i1 = Port.newCells();
        Port.Cells i2 = Port.newCells();
        Port.Cells i3 = Port.newCells();
        Port.Cells i4 = Port.newCells();
        Port.Cells i5 = Port.newCells();
        byte[] cb = utf8(cfg);
        int n = Url.clean(inp, cb, 0, cb.length);
        int config = Url.parse(o, recs, tmp, inp, 0, n, -1, i1, i2, i3, i4, i5);
        if (Url.field(recs, config, Url.ufValid()) != 1) {
            Port.cellsPush(outv, 0);
            Port.cellsPush(outv, 0);
            return;
        }
        int r = Docurl.documentBase(o, recs, tmp, inp, nodes, attrs, text,
            root, config, i1, i2, i3, i4, i5);
        Port.Cells sink = Port.newCells();
        Url.serialize(sink, o, recs, r);
        Port.cellsPush(outv, 1);
        Port.cellsPush(outv, 1);
        pushText(outv, bytesText(sink, 0, Port.cellsLen(sink)));
    }

    // ------------------------------------------------------ the tree walk

    static final class TWalk {
        Port.Cells nodes = Port.newCells();
        Port.Cells attrs = Port.newCells();
        Port.Cells text = Port.newCells();
        Port.Cells slotof = Port.newCells();
        Port.Cells out = Port.newCells();
        int n;

        int field(int nd, int f) { return Dom.nodeAt(nodes, nd, f); }

        String str(int at, int span) {
            if (span <= 0) return "";
            return runeText(text, at, span);
        }

        void marker(int depth) {
            Port.cellsPush(out, depth);
            Port.cellsPush(out, 7);
            for (int i = 0; i < 4; i++) Port.cellsPush(out, 0);
            for (int i = 0; i < 4; i++) pushText(out, "");
            Port.cellsPush(out, -1);
            Port.cellsPush(out, -1);
            n++;
        }

        void self(int nd, int depth) {
            int kind = field(nd, Dom.nfKind());
            if (kind == Dom.nkDocument()) return;
            int cls = treeClass(kind);
            if (cls < 0) return;
            List<Object[]> as = new ArrayList<>();
            if (cls == 0) {
                for (int a = field(nd, Dom.nfAttrs()); a >= 0;
                     a = Dom.attrAt(attrs, a, Dom.afNext())) {
                    int ans = treeAttrNs(Dom.attrAt(attrs, a, Dom.afNs()));
                    String nm = str(Dom.attrAt(attrs, a, Dom.afName()),
                                    Dom.attrAt(attrs, a, Dom.afNameSpan()));
                    String vv = str(Dom.attrAt(attrs, a, Dom.afValue()),
                                    Dom.attrAt(attrs, a, Dom.afValueSpan()));
                    as.add(new Object[] { ans, nm, vv });
                }
            }
            int mode = 0, flags = 0;
            if (cls == 6) {
                if (field(nd, Dom.nfShadowMode()) == Dom.srClosed()) mode = 1;
                int raw = field(nd, Dom.nfShadowFlags());
                int[] bits = { Dom.srDelegatesFocus(), Dom.srSerializable(),
                               Dom.srClonable(), Dom.srManualSlots(),
                               Dom.srScopedRegistry() };
                for (int i = 0; i < bits.length; i++) {
                    if ((raw & bits[i]) != 0) flags |= 1 << i;
                }
            }
            String pub = "", sys = "", data = "";
            int pubSpan = -1, sysSpan = -1;
            if (cls == 3) {
                pubSpan = field(nd, Dom.nfPublicSpan());
                sysSpan = field(nd, Dom.nfSystemSpan());
                pub = str(field(nd, Dom.nfPublic()), pubSpan);
                sys = str(field(nd, Dom.nfSystem()), sysSpan);
            }
            if (cls == 4) {
                data = str(field(nd, Dom.nfData()), field(nd, Dom.nfDataSpan()));
            }
            Port.cellsPush(out, depth);
            Port.cellsPush(out, cls);
            Port.cellsPush(out, treeNs(field(nd, Dom.nfNs())));
            Port.cellsPush(out, as.size());
            Port.cellsPush(out, mode);
            Port.cellsPush(out, flags);
            pushText(out, str(field(nd, Dom.nfStart()), field(nd, Dom.nfSpan())));
            pushText(out, pub);
            pushText(out, sys);
            pushText(out, data);
            Port.cellsPush(out, pubSpan);
            Port.cellsPush(out, sysSpan);
            for (Object[] a : as) {
                Port.cellsPush(out, (Integer) a[0]);
                pushText(out, (String) a[1]);
                pushText(out, (String) a[2]);
            }
            n++;
        }

        List<Integer> assignedTo(int slot) {
            List<Integer> outv = new ArrayList<>();
            if (Slots.slotOf(slotof, slot) != -1) return outv;
            int root = slot;
            while (root >= 0 && field(root, Dom.nfKind()) != Dom.nkShadow()) {
                root = field(root, Dom.nfParent());
            }
            if (root < 0) return outv;
            int host = field(root, Dom.nfParent());
            if (host < 0) return outv;
            for (int c = Dom.firstChild(nodes, host); c >= 0; c = field(c, Dom.nfNext())) {
                if (Slots.slotOf(slotof, c) == slot) outv.add(c);
            }
            return outv;
        }

        void walk(int nd, int depth) {
            self(nd, depth);
            if (field(nd, Dom.nfKind()) == Dom.nkElement()) {
                List<Integer> kids = assignedTo(nd);
                if (kids.size() > 0) {
                    marker(depth + 1);
                    for (int k : kids) walk(k, depth + 2);
                }
            }
            int next = depth;
            if (field(nd, Dom.nfKind()) != Dom.nkDocument()) next++;
            int sh = field(nd, Dom.nfShadow());
            if (sh >= 0) walk(sh, next);
            for (int c = Dom.firstChild(nodes, nd); c >= 0; c = field(c, Dom.nfNext())) {
                walk(c, next);
            }
        }

        void flatWalk(int nd, int depth) {
            if (field(nd, Dom.nfKind()) != Dom.nkDocument()) {
                self(nd, depth);
                depth++;
            }
            Port.Cells kids = Port.newCells();
            Port.Cells stack = Port.newCells();
            int got = Flat.flatChildren(kids, stack, nodes, slotof, nd);
            for (int i = 0; i < got; i++) flatWalk(Port.cellsAt(kids, i), depth);
        }
    }

    static int treeNs(int ns) {
        if (ns == Dom.nsMathml()) return 1;
        if (ns == Dom.nsSvg()) return 2;
        return 0;
    }

    static int treeAttrNs(int ns) {
        if (ns == Dom.anXlink()) return 1;
        if (ns == Dom.anXml()) return 2;
        if (ns == Dom.anXmlns()) return 3;
        return 0;
    }

    static int treeClass(int kind) {
        if (kind == Dom.nkElement()) return 0;
        if (kind == Dom.nkText()) return 1;
        if (kind == Dom.nkComment()) return 2;
        if (kind == Dom.nkDoctype()) return 3;
        if (kind == Dom.nkPi()) return 4;
        if (kind == Dom.nkFragment()) return 5;
        if (kind == Dom.nkShadow()) return 6;
        return -1;
    }

    static int[] treeContext(String spec) {
        int space = Dom.nsHtml();
        String name = spec;
        int i = spec.indexOf(' ');
        if (i >= 0) {
            String a = spec.substring(0, i);
            name = spec.substring(i + 1);
            if (a.equals("svg")) space = Dom.nsSvg();
            else if (a.equals("math")) space = Dom.nsMathml();
        }
        byte[] nb = utf8(name);
        return new int[] { Tags.tagIdBlob(nb, 0, nb.length), space };
    }

    static int treeMode(int tag, int space) {
        if (space != Dom.nsHtml()) return 0;
        if (tag == Tags.tagTitle() || tag == Tags.tagTextarea()) return 1;
        if (tag == Tags.tagStyle() || tag == Tags.tagXmp()
            || tag == Tags.tagIframe() || tag == Tags.tagNoembed()
            || tag == Tags.tagNoframes()) return 2;
        if (tag == Tags.tagScript()) return 3;
        if (tag == Tags.tagPlaintext()) return 4;
        return 0;
    }

    static void annotDocBlank(Port.Cells outv, int found) {
        Port.cellsPush(outv, found);
        Port.cellsPush(outv, 0);
        Port.cellsPush(outv, 0);
        Port.cellsPush(outv, 1);
        pushText(outv, "");
    }

    static void annotDocRow(Port.Cells outv, Port.Cells c) {
        String html = caseField(c, 0);
        String on = caseField(c, 1);
        Port.Cells nodes = Port.newCells();
        Port.Cells attrs = Port.newCells();
        Port.Cells text = Port.newCells();
        int root = Tree.build(utf8(html), nodes, attrs, text,
            Port.newCells(), Port.newCells(),
            Port.newCells(), Port.newCells());
        Port.cellsPush(outv, Annot.countRegistry(nodes, text, root));
        if (on.isEmpty()) { annotDocBlank(outv, 1); return; }
        int del = byIdIn(nodes, attrs, text, on);
        if (del < 0) { annotDocBlank(outv, 0); return; }
        int ann = Annot.expandedAt(nodes, text, del);
        if (ann < 0) { annotDocBlank(outv, 1); return; }
        int at = Annot.commentAt(nodes, ann);
        int span = Annot.commentLen(nodes, ann);
        Port.Cells dw = Port.newCells();
        int ok = Annot.readPayload(dw, text,
            Annot.payloadAt(text, at, span), Annot.payloadLen(span));
        Port.cellsPush(outv, 1);
        Port.cellsPush(outv, 1);
        Port.cellsPush(outv, ok);
        Port.cellsPush(outv, 1);
        pushText(outv, runeText(dw, 0, Port.cellsLen(dw)));
    }

    // Plays the EMBEDDER for `test/annot`'s `runs`.
    static final class Answer {
        int flags;
        byte[] shadow = new byte[0];
        byte[] kids = new byte[0];
        byte[] state = new byte[0];
    }

    static Answer expanderAnswer(Port.Cells nodes, Port.Cells attrs,
                                 Port.Cells text, int el) {
        Answer an = new Answer();
        for (int a = Dom.nodeAt(nodes, el, Dom.nfAttrs()); a >= 0;
             a = Dom.attrAt(attrs, a, Dom.afNext())) {
            String nm = attrName(attrs, text, a);
            byte[] v = utf8(attrValue(attrs, text, a));
            if (nm.equals("data-shadow")) {
                an.flags |= Expand.xaShadow();
                an.shadow = v;
            } else if (nm.equals("data-children")) {
                an.flags |= Expand.xaChildren();
                an.kids = v;
            } else if (nm.equals("data-state")) {
                an.flags |= Expand.xaState();
                an.state = v;
            }
        }
        return an;
    }

    static int docElement(Port.Cells nodes, int root) {
        for (int c = Dom.firstChild(nodes, root); c >= 0;
             c = Dom.nodeAt(nodes, c, Dom.nfNext())) {
            if (Dom.nodeAt(nodes, c, Dom.nfKind()) == Dom.nkElement()) return c;
        }
        return root;
    }

    static void copyInto(Port.Cells outv, Port.Cells body) {
        for (int i = 0; i < Port.cellsLen(body); i++) {
            Port.cellsPush(outv, Port.cellsAt(body, i));
        }
    }

    static void annotRunRow(Port.Cells outv, Port.Cells c) {
        String html = caseField(c, 0);
        String spec = caseField(c, 1);
        AnnotWorld w = annotSetup(html, spec);
        Port.Cells state = Port.newCells();
        Expand.xdInit(state, w.root);
        Port.Cells stack = Port.newCells();
        Port.Cells st = Port.newCells();
        Port.Cells afe = Port.newCells();
        Port.Cells toks = Port.newCells();
        int runs = 0;
        while (runs < 64) {
            int el = Expand.xdNext(state, w.reg, w.was, w.nodes, w.text);
            if (el < 0) break;
            runs++;
            Answer an = expanderAnswer(w.nodes, w.attrs, w.text, el);
            Expand.xdApply(state, w.nodes, w.attrs, w.text, stack, st,
                afe, toks, Port.newCells(), el, an.flags, an.shadow,
                an.kids, an.state);
        }
        TWalk tw = new TWalk();
        tw.nodes = w.nodes;
        tw.attrs = w.attrs;
        tw.text = w.text;
        tw.out = Port.newCells();
        tw.n = 0;
        tw.walk(docElement(w.nodes, w.root), 0);
        Port.cellsPush(outv, runs);
        Port.cellsPush(outv, tw.n);
        copyInto(outv, tw.out);
    }

    static void annotCycleRow(Port.Cells outv, Port.Cells c) {
        String html = caseField(c, 0);
        String spec = caseField(c, 1);
        String force = caseField(c, 2);
        AnnotWorld w = annotSetup(html, spec);
        int cel = byIdIn(w.nodes, w.attrs, w.text, force);
        if (cel < 0) {
            Port.cellsPush(outv, 0);
            Port.cellsPush(outv, 0);
            Port.cellsPush(outv, 0);
            return;
        }
        Port.Cells state = Port.newCells();
        Expand.xdInit(state, w.root);
        Expand.xdNext(state, w.reg, w.was, w.nodes, w.text);
        int got = Expand.xdForce(state, w.reg, w.was, w.nodes, w.text, cel);
        int cn = Expand.xdDepth(state);
        Port.cellsPush(outv, 1);
        Port.cellsPush(outv, got == Expand.xdCycle() ? 1 : 0);
        Port.cellsPush(outv, cn);
        for (int i = 0; i < cn; i++) pushText(outv, annotIdOf(w, Expand.xdAt(state, i)));
    }

    static void annotApplyRow(Port.Cells outv, Port.Cells c) {
        String html = caseField(c, 0);
        String on = caseField(c, 1);
        int parts = caseCells(c, 2).get(0);
        String shadow = caseField(c, 3);
        String kids = caseField(c, 4);
        String state = caseField(c, 5);

        TWalk w = new TWalk();
        Port.Cells stack = Port.newCells();
        Port.Cells st = Port.newCells();
        Port.Cells afe = Port.newCells();
        Port.Cells toks = Port.newCells();
        Tree.build(utf8(html), w.nodes, w.attrs, w.text, stack, st, afe, toks);
        int ael = byIdIn(w.nodes, w.attrs, w.text, on);
        if (ael < 0) {
            Port.cellsPush(outv, 0);
            Port.cellsPush(outv, 0);
            return;
        }
        int flags = 0;
        byte[] sh = new byte[0], kd = new byte[0], stt = new byte[0];
        if ((parts & 1) != 0) {
            flags |= Expand.xaShadow();
            sh = utf8(shadow);
        }
        if ((parts & 2) != 0) {
            flags |= Expand.xaChildren();
            kd = utf8(kids);
        }
        if ((parts & 4) != 0) {
            flags |= Expand.xaState();
            stt = utf8(state);
        }
        Expand.applyAnswer(w.nodes, w.attrs, w.text, Port.newCells(),
            Port.newCells(), Port.newCells(), Port.newCells(),
            Port.newCells(), ael, flags, sh, kd, stt);

        w.out = Port.newCells();
        w.n = 0;
        w.walk(ael, 0);
        Port.cellsPush(outv, 1);
        Port.cellsPush(outv, w.n);
        copyInto(outv, w.out);
    }

    static void treeRow(Port.Cells outv, Port.Cells c) {
        String html = caseField(c, 0);
        String ctx = caseField(c, 1);
        TWalk w = new TWalk();
        byte[] b = utf8(html);
        Port.Cells stack = Port.newCells();
        Port.Cells st = Port.newCells();
        Port.Cells afe = Port.newCells();
        Port.Cells toks = Port.newCells();
        int root;
        if (ctx.isEmpty()) {
            root = Tree.build(b, w.nodes, w.attrs, w.text, stack, st, afe, toks);
        } else {
            int[] ts = treeContext(ctx);
            root = Tree.buildFragment(b, w.nodes, w.attrs, w.text, stack, st,
                afe, toks, ts[0], ts[1], treeMode(ts[0], ts[1]), 0);
        }
        Slots.assign(w.slotof, w.nodes, w.attrs, w.text);

        w.out = Port.newCells();
        w.n = 0;
        if (ctx.isEmpty()) {
            w.walk(root, 0);
        } else {
            for (int k = Dom.firstChild(w.nodes, root); k >= 0; k = w.field(k, Dom.nfNext())) {
                w.walk(k, 0);
            }
        }
        int ntree = w.n;
        Port.Cells body = w.out;
        w.out = Port.newCells();
        w.n = 0;
        w.flatWalk(root, 0);
        int nflat = w.n;
        Port.Cells flatBody = w.out;

        Port.cellsPush(outv, ntree);
        copyInto(outv, body);
        Port.cellsPush(outv, nflat);
        copyInto(outv, flatBody);
    }

    static void tokenRow(Port.Cells outv, Port.Cells c) {
        String src = caseField(c, 0);
        int mode = caseCells(c, 1).get(0);
        String tag = caseField(c, 2);
        Port.Cells s = Port.newCells();
        Tokens.tokenizeIn(s, utf8(src), mode, utf8(tag));
        int n = Port.cellsLen(s);
        Port.cellsPush(outv, n);
        copyInto(outv, s);
    }

    // The id of an element, "" for none -- the selector rows' `idOf`.
    static String idOf(Port.Cells nodes, Port.Cells attrs,
                       Port.Cells text, int n) {
        if (n < 0) return "";
        for (int a = Dom.nodeAt(nodes, n, Dom.nfAttrs()); a >= 0;
             a = Dom.attrAt(attrs, a, Dom.afNext())) {
            if (attrName(attrs, text, a).equals("id")) return attrValue(attrs, text, a);
        }
        return "";
    }

    // THE DOCUMENT ELEMENT IS THE ROOT FOR `:root`, and it is the LAST
    // element child rather than the first -- `driver.go` says why.
    static int lastDocElement(Port.Cells nodes, int root) {
        int docEl = -1;
        for (int k = Dom.firstChild(nodes, root); k >= 0;
             k = Dom.nodeAt(nodes, k, Dom.nfNext())) {
            if (Dom.nodeAt(nodes, k, Dom.nfKind()) == Dom.nkElement()) docEl = k;
        }
        return docEl;
    }

    static void selectorRow(Port.Cells outv, Port.Cells c) {
        String html = caseField(c, 0);
        String sel = caseField(c, 1);
        Port.Cells nodes = Port.newCells();
        Port.Cells attrs = Port.newCells();
        Port.Cells text = Port.newCells();
        Port.Cells slotof = Port.newCells();
        int root = Tree.build(utf8(html), nodes, attrs, text,
            Port.newCells(), Port.newCells(),
            Port.newCells(), Port.newCells());
        Slots.assign(slotof, nodes, attrs, text);

        byte[] sb = utf8(sel);
        Port.Cells toks = Port.newCells();
        Csstokens.cssTokenize(toks, sb);
        Port.Cells prog = Port.newCells();
        if (Selectors.parseSelector(prog, sb, toks) < 0) {
            Port.cellsPush(outv, 0);
            Port.cellsPush(outv, 0);
            return;
        }
        int docEl = lastDocElement(nodes, root);
        Port.Cells bounds = Port.newCells();
        Port.Cells reg = Port.newCells();
        List<String> ids = new ArrayList<>();
        List<Integer> stack = new ArrayList<>();
        stack.add(root);
        while (!stack.isEmpty()) {
            int n = stack.remove(stack.size() - 1);
            if (Dom.nodeAt(nodes, n, Dom.nfKind()) == Dom.nkElement()) {
                if (Selectors.matches(nodes, attrs, text, sb, toks, prog,
                        bounds, n, docEl, slotof, reg, -1) == 1) {
                    String id = idOf(nodes, attrs, text, n);
                    if (id.length() > 0) ids.add(id);
                }
            }
            List<Integer> kids = new ArrayList<>();
            for (int ch = Dom.firstChild(nodes, n); ch >= 0;
                 ch = Dom.nodeAt(nodes, ch, Dom.nfNext())) {
                kids.add(ch);
            }
            for (int i = kids.size() - 1; i >= 0; i--) stack.add(kids.get(i));
        }
        Port.cellsPush(outv, 1);
        Port.cellsPush(outv, ids.size());
        for (String id : ids) pushText(outv, id);
    }

    static void specRow(Port.Cells outv, Port.Cells c) {
        String sel = caseField(c, 0);
        byte[] sb = utf8(sel);
        Port.Cells toks = Port.newCells();
        Csstokens.cssTokenize(toks, sb);
        Port.Cells prog = Port.newCells();
        if (Selectors.parseSelector(prog, sb, toks) < 0) {
            for (int i = 0; i < 4; i++) Port.cellsPush(outv, 0);
            return;
        }
        int sp = Selectors.specificity(prog, 0);
        Port.cellsPush(outv, 1);
        Port.cellsPush(outv, sp / 1048576);
        Port.cellsPush(outv, (sp / 1024) % 1024);
        Port.cellsPush(outv, sp % 1024);
    }

    // Every element in document order, descending into shadow roots the way
    // `ScopedRow` and `ExpandRow` do: the shadow root is pushed AFTER the
    // children, so it is visited first.
    interface Visit { void at(int n); }

    static void walkWithShadows(Port.Cells nodes, int root, Visit v) {
        List<Integer> stack = new ArrayList<>();
        stack.add(root);
        while (!stack.isEmpty()) {
            int n = stack.remove(stack.size() - 1);
            if (Dom.nodeAt(nodes, n, Dom.nfKind()) == Dom.nkElement()) v.at(n);
            List<Integer> kids = new ArrayList<>();
            for (int ch = Dom.firstChild(nodes, n); ch >= 0;
                 ch = Dom.nodeAt(nodes, ch, Dom.nfNext())) {
                kids.add(ch);
            }
            for (int i = kids.size() - 1; i >= 0; i--) stack.add(kids.get(i));
            int sh = Dom.nodeAt(nodes, n, Dom.nfShadow());
            if (sh >= 0) stack.add(sh);
        }
    }

    static void scopedRow(Port.Cells outv, Port.Cells c) {
        String html = caseField(c, 0);
        String sel = caseField(c, 1);
        String scopeId = caseField(c, 2);
        String regSpec = caseField(c, 3);
        String detachId = caseField(c, 4);

        Port.Cells nodes = Port.newCells();
        Port.Cells attrs = Port.newCells();
        Port.Cells text = Port.newCells();
        Port.Cells slotof = Port.newCells();
        int root = Tree.build(utf8(html), nodes, attrs, text,
            Port.newCells(), Port.newCells(),
            Port.newCells(), Port.newCells());
        Slots.assign(slotof, nodes, attrs, text);

        List<Integer> all = new ArrayList<>();
        walkWithShadows(nodes, root, all::add);
        java.util.function.ToIntFunction<String> byId = want -> {
            for (int n : all) if (idOf(nodes, attrs, text, n).equals(want)) return n;
            return -1;
        };

        Port.Cells reg = Port.newCells();
        buildRegistry(reg, text, regSpec);
        if (detachId.length() > 0) {
            int n = byId.applyAsInt(detachId);
            if (n >= 0) Dom.detach(nodes, n);
        }

        byte[] sb = utf8(sel);
        Port.Cells toks = Port.newCells();
        Csstokens.cssTokenize(toks, sb);
        Port.Cells prog = Port.newCells();
        if (Selectors.parseSelector(prog, sb, toks) < 0) {
            Port.cellsPush(outv, 0);
            Port.cellsPush(outv, 0);
            return;
        }
        int scope = -1;
        if (scopeId.length() > 0) {
            int host = byId.applyAsInt(scopeId);
            if (host >= 0) scope = Dom.nodeAt(nodes, host, Dom.nfShadow());
        }
        int docEl = lastDocElement(nodes, root);
        Port.Cells bounds = Port.newCells();
        List<String> ids = new ArrayList<>();
        for (int n : all) {
            if (Selectors.matches(nodes, attrs, text, sb, toks, prog,
                    bounds, n, docEl, slotof, reg, scope) == 1) {
                String id = idOf(nodes, attrs, text, n);
                if (id.length() > 0) ids.add(id);
            }
        }
        Port.cellsPush(outv, 1);
        Port.cellsPush(outv, ids.size());
        for (String id : ids) pushText(outv, id);
    }

    static void expandRow(Port.Cells outv, Port.Cells c) {
        String html = caseField(c, 0);
        String kind = caseField(c, 1);
        String fromId = caseField(c, 2);
        String sel = caseField(c, 3);
        String detachId = caseField(c, 4);

        Port.Cells nodes = Port.newCells();
        Port.Cells attrs = Port.newCells();
        Port.Cells text = Port.newCells();
        Port.Cells slotof = Port.newCells();
        int root = Tree.build(utf8(html), nodes, attrs, text,
            Port.newCells(), Port.newCells(),
            Port.newCells(), Port.newCells());
        Slots.assign(slotof, nodes, attrs, text);

        Map<String, Integer> byId = new HashMap<>();
        walkWithShadows(nodes, root, n -> {
            String id = idOf(nodes, attrs, text, n);
            if (id.length() > 0 && !byId.containsKey(id)) byId.put(id, n);
        });
        java.util.function.ToIntFunction<String> find = want -> byId.getOrDefault(want, -1);

        if (detachId.length() > 0) {
            int n = find.applyAsInt(detachId);
            if (n >= 0) Dom.detach(nodes, n);
        }
        int el = find.applyAsInt(fromId);
        if (el < 0) {
            Port.cellsPush(outv, 0);
            Port.cellsPush(outv, 0);
            return;
        }
        int docEl = lastDocElement(nodes, root);
        Port.Cells reg = Port.newCells();
        Port.Cells list = Port.newCells();
        List<String> named = null;
        if (kind.equals("children")) {
            Expand.children(list, nodes, el);
        } else if (kind.equals("ancestors")) {
            Expand.ancestors(list, nodes, el);
        } else if (kind.equals("root")) {
            int n = Expand.rootOf(nodes, el);
            int k = Dom.nodeAt(nodes, n, Dom.nfKind());
            if (k == Dom.nkDocument()) {
                named = new ArrayList<>(Arrays.asList("document"));
            } else if (k == Dom.nkShadow()) {
                named = new ArrayList<>(Arrays.asList(
                    "shadow:" + idOf(nodes, attrs, text, Dom.nodeAt(nodes, n, Dom.nfParent()))));
            } else {
                String id = idOf(nodes, attrs, text, n);
                named = id.length() > 0 ? new ArrayList<>(Arrays.asList(id)) : new ArrayList<>();
            }
        } else if (kind.equals("live")) {
            named = Expand.live(nodes, el, root) == 1
                ? new ArrayList<>(Arrays.asList(fromId)) : new ArrayList<>();
        } else if (kind.equals("closest") || kind.equals("query")) {
            byte[] sb = utf8(sel);
            Port.Cells toks = Port.newCells();
            Csstokens.cssTokenize(toks, sb);
            Port.Cells prog = Port.newCells();
            if (Selectors.parseSelector(prog, sb, toks) < 0) {
                Port.cellsPush(outv, 0);
                Port.cellsPush(outv, 0);
                return;
            }
            Port.Cells bounds = Port.newCells();
            if (kind.equals("closest")) {
                int n = Expand.closest(nodes, attrs, text, sb, toks, prog,
                    bounds, el, docEl, slotof, reg, -1);
                String id = idOf(nodes, attrs, text, n);
                named = (n < 0 || id.length() == 0)
                    ? new ArrayList<>() : new ArrayList<>(Arrays.asList(id));
            } else {
                Expand.query(list, nodes, attrs, text, sb, toks, prog,
                    bounds, el, docEl, slotof, reg, -1);
            }
        } else {
            Port.cellsPush(outv, 0);
            Port.cellsPush(outv, 0);
            return;
        }
        List<String> ids = named;
        if (ids == null) {
            ids = new ArrayList<>();
            for (int i = 0; i < Port.cellsLen(list); i++) {
                String id = idOf(nodes, attrs, text, Port.cellsAt(list, i));
                if (id.length() > 0) ids.add(id);
            }
        }
        Port.cellsPush(outv, 1);
        Port.cellsPush(outv, ids.size());
        for (String id : ids) pushText(outv, id);
    }

    public static void main(String[] argv) throws IOException {
        java.util.Locale.setDefault(java.util.Locale.ROOT);
        System.setOut(new java.io.PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.out), true, java.nio.charset.StandardCharsets.UTF_8));
        System.setErr(new java.io.PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.err), true, java.nio.charset.StandardCharsets.UTF_8));
        String stage = "", kind = "";
        for (String a : argv) {
            if (a.startsWith("--stage=")) stage = a.substring(8);
            else if (a.startsWith("--kind=")) kind = a.substring(7);
            else if (a.startsWith("--base=") || a.startsWith("--root=")) continue;
            else if (!a.startsWith("--")) continue;
            else die("unknown argument " + a);
        }
        if (!stage.equals("rows")) {
            // A STAGE THIS ARM CANNOT ANSWER IS REFUSED, not answered empty.
            die("this arm has only --stage=rows (render-java answers --stage=render and --stage=bundle)");
        }
        Port.Cells inCells = cellsOf(new String(System.in.readAllBytes(), StandardCharsets.UTF_8));
        int rows = Bundle.bnCount(inCells, Bundle.scCase());
        if (rows < 0) die("stdin is not a bundle");
        StringBuilder sb = new StringBuilder();
        Bundle.bnBegin(sb, rows);
        Port.Cells c2 = Port.newCells();
        // A CURSOR AND NOT AN ORDINAL -- D584.
        for (int at = Bundle.bnCursor(inCells); at >= 0; at = Bundle.bnStep(inCells, at)) {
            if (Bundle.bnKindAt(inCells, at) != Bundle.scCase()) continue;
            Bundle.bnLoadAt(c2, inCells, at);
            Port.Cells outv = Port.newCells();
            switch (kind) {
                case "urls": urlRow(outv, c2); break;
                case "graphemes":
                    boundaryRow(outv, c2, Graphemes::grBreakBetween, Graphemes::grCount); break;
                case "words":
                    boundaryRow(outv, c2, Words::wbBreakBetween, Words::wbCount); break;
                case "linebreak":
                    boundaryRow(outv, c2, Linebreak::lbBreakBetween, null); break;
                case "normalize": normalizeRow(outv, c2); break;
                case "bidiclasses": bidiRow(outv, c2, false); break;
                case "bidichars": bidiRow(outv, c2, true); break;
                case "wm": wmRow(outv, c2); break;
                case "docurl": docurlRow(outv, c2); break;
                case "treeconf": treeRow(outv, c2); break;
                case "conformance": tokenRow(outv, c2); break;
                case "selectors": selectorRow(outv, c2); break;
                case "selscoped": scopedRow(outv, c2); break;
                case "specificity": specRow(outv, c2); break;
                case "selexpand": expandRow(outv, c2); break;
                case "annotpayload": annotPayloadRow(outv, c2); break;
                case "annotregistry": annotRegistryRow(outv, c2); break;
                case "annotreadback": annotReadBackRow(outv, c2); break;
                case "annotdecide": annotDecideRow(outv, c2); break;
                case "annotpending": annotPendingRow(outv, c2); break;
                case "annotbatch": annotBatchRow(outv, c2); break;
                case "annotapply": annotApplyRow(outv, c2); break;
                case "annotrun": annotRunRow(outv, c2); break;
                case "annotcycle": annotCycleRow(outv, c2); break;
                case "annotdoc": annotDocRow(outv, c2); break;
                case "logical": logicalRow(outv, c2); break;
                default: die("unknown --kind " + kind); break;
            }
            Bundle.bnSection(sb, Bundle.scAnswer(), outv);
        }
        PrintStream out = new PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.out), false, "UTF-8");
        out.print(sb);
        out.flush();
    }
}
