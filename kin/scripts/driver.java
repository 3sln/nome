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

    static nome.Port.Cells cellsOf(String text) {
        nome.Port.Cells c = nome.Port.newCells();
        for (String f : fields(text)) {
            int n = 0;
            try {
                n = Integer.parseInt(f);
            } catch (NumberFormatException e) {
                die("the bundle held something that is not an integer: " + f);
            }
            nome.Port.cellsPush(c, n);
        }
        return c;
    }

    // The `nth` field of a case section as its cells: `nfields` then
    // `len cells...` per field.
    static List<Integer> caseCells(nome.Port.Cells c, int nth) {
        int n = nome.Port.cellsAt(c, 0);
        List<Integer> outv = new ArrayList<>();
        if (nth >= n) return outv;
        int i = 1;
        for (int f = 0; f < n; f++) {
            int span = nome.Port.cellsAt(c, i);
            if (f == nth) {
                for (int j = 0; j < span; j++) {
                    outv.add(nome.Port.cellsAt(c, i + 1 + j));
                }
                return outv;
            }
            i += 1 + span;
        }
        return outv;
    }

    static String caseField(nome.Port.Cells c, int nth) {
        List<Integer> cells = caseCells(c, nth);
        byte[] b = new byte[cells.size()];
        for (int i = 0; i < cells.size(); i++) b[i] = (byte) (int) cells.get(i);
        return fromUtf8(b);
    }

    static void buildRegistry(nome.Port.Cells reg, nome.Port.Cells text, String spec) {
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
            nome.Registry.register(reg, text, tb, 0, nb.length, tat, tlen);
        }
    }

    static void pushRunes(nome.Port.Cells text, String s) {
        s.codePoints().forEach(cp -> nome.Port.cellsPush(text, cp));
    }

    static void annotRegistryRow(nome.Port.Cells outv, nome.Port.Cells c) {
        String spec = caseField(c, 0);
        nome.Port.Cells text = nome.Port.newCells();
        nome.Port.Cells reg = nome.Port.newCells();
        buildRegistry(reg, text, spec);
        nome.Port.Cells w = nome.Port.newCells();
        nome.Annot.writeRegistry(w, reg, text);
        nome.Port.cellsPush(outv, 1);
        pushText(outv, runeText(w, 0, nome.Port.cellsLen(w)));
    }

    static void annotReadBackRow(nome.Port.Cells outv, nome.Port.Cells c) {
        String comment = caseField(c, 0);
        nome.Port.Cells text = nome.Port.newCells();
        nome.Port.Cells reg = nome.Port.newCells();
        nome.Port.Cells tmp = nome.Port.newCells();
        int at = nome.Port.cellsLen(text);
        pushRunes(text, comment);
        int span = nome.Port.cellsLen(text) - at;
        nome.Annot.readRegistry(reg, tmp, text,
            nome.Annot.payloadAt(text, at, span), nome.Annot.payloadLen(span));
        nome.Port.Cells w = nome.Port.newCells();
        nome.Annot.writeRegistry(w, reg, text);
        nome.Port.cellsPush(outv, 1);
        pushText(outv, runeText(w, 0, nome.Port.cellsLen(w)));
    }

    static String attrName(nome.Port.Cells attrs, nome.Port.Cells text, int a) {
        return runeText(text, nome.Dom.attrAt(attrs, a, nome.Dom.afName()),
            nome.Dom.attrAt(attrs, a, nome.Dom.afNameSpan()));
    }

    static String attrValue(nome.Port.Cells attrs, nome.Port.Cells text, int a) {
        return runeText(text, nome.Dom.attrAt(attrs, a, nome.Dom.afValue()),
            nome.Dom.attrAt(attrs, a, nome.Dom.afValueSpan()));
    }

    static int byIdIn(nome.Port.Cells nodes, nome.Port.Cells attrs,
                      nome.Port.Cells text, String want) {
        int n = nome.Port.cellsLen(nodes) / nome.Dom.nodeStride();
        for (int el = 0; el < n; el++) {
            if (nome.Dom.nodeAt(nodes, el, nome.Dom.nfKind()) != nome.Dom.nkElement()) continue;
            for (int a = nome.Dom.nodeAt(nodes, el, nome.Dom.nfAttrs()); a >= 0;
                 a = nome.Dom.attrAt(attrs, a, nome.Dom.afNext())) {
                if (!attrName(attrs, text, a).equals("id")) continue;
                if (attrValue(attrs, text, a).equals(want)) return el;
            }
        }
        return -1;
    }

    static String decisionName(int v) {
        if (v == nome.Annot.xdUntouched()) return "untouched";
        if (v == nome.Annot.xdRun()) return "run";
        if (v == nome.Annot.xdStale()) return "stale";
        if (v == nome.Annot.xdSkip()) return "skip";
        return "?";
    }

    static final class AnnotWorld {
        nome.Port.Cells nodes, attrs, text, reg, was;
        int root;
    }

    static AnnotWorld annotSetup(String html, String spec) {
        AnnotWorld w = new AnnotWorld();
        w.nodes = nome.Port.newCells();
        w.attrs = nome.Port.newCells();
        w.text = nome.Port.newCells();
        w.root = nome.Tree.build(utf8(html), w.nodes, w.attrs, w.text,
            nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells());
        w.reg = nome.Port.newCells();
        buildRegistry(w.reg, w.text, spec);
        w.was = nome.Port.newCells();
        int rc = nome.Annot.firstRegistry(w.nodes, w.text, w.root);
        if (rc >= 0) {
            int at = nome.Annot.commentAt(w.nodes, rc);
            int span = nome.Annot.commentLen(w.nodes, rc);
            nome.Annot.readRegistry(w.was, nome.Port.newCells(), w.text,
                nome.Annot.payloadAt(w.text, at, span), nome.Annot.payloadLen(span));
        }
        return w;
    }

    static String annotIdOf(AnnotWorld w, int el) {
        if (el < 0) return "";
        for (int a = nome.Dom.nodeAt(w.nodes, el, nome.Dom.nfAttrs()); a >= 0;
             a = nome.Dom.attrAt(w.attrs, a, nome.Dom.afNext())) {
            if (!attrName(w.attrs, w.text, a).equals("id")) continue;
            return attrValue(w.attrs, w.text, a);
        }
        return "";
    }

    static void annotPendingRow(nome.Port.Cells outv, nome.Port.Cells c) {
        String html = caseField(c, 0);
        String spec = caseField(c, 1);
        String from = caseField(c, 2);
        AnnotWorld w = annotSetup(html, spec);
        if (from.isEmpty()) {
            nome.Port.cellsPush(outv, 1);
            nome.Port.cellsPush(outv, 1);
            pushText(outv, annotIdOf(w, nome.Expand.nextPending(
                w.reg, w.was, w.nodes, w.text, w.root)));
            return;
        }
        int pel = byIdIn(w.nodes, w.attrs, w.text, from);
        if (pel < 0) {
            nome.Port.cellsPush(outv, 0);
            nome.Port.cellsPush(outv, 1);
            pushText(outv, "");
            return;
        }
        nome.Port.cellsPush(outv, 1);
        nome.Port.cellsPush(outv, 1);
        pushText(outv, annotIdOf(w, nome.Expand.outermostPending(
            w.reg, w.was, w.nodes, w.text, pel)));
    }

    static void annotBatchRow(nome.Port.Cells outv, nome.Port.Cells c) {
        String html = caseField(c, 0);
        String spec = caseField(c, 1);
        AnnotWorld w = annotSetup(html, spec);
        nome.Port.Cells batch = nome.Port.newCells();
        nome.Expand.xdBatch(batch, w.reg, w.was, w.nodes, w.text, w.root);
        int bn = nome.Port.cellsLen(batch);
        nome.Port.cellsPush(outv, 1);
        nome.Port.cellsPush(outv, bn);
        for (int i = 0; i < bn; i++) pushText(outv, annotIdOf(w, nome.Port.cellsAt(batch, i)));
    }

    static void annotDecideRow(nome.Port.Cells outv, nome.Port.Cells c) {
        String html = caseField(c, 0);
        String spec = caseField(c, 1);
        String id = caseField(c, 2);
        AnnotWorld w = annotSetup(html, spec);
        int el = byIdIn(w.nodes, w.attrs, w.text, id);
        if (el < 0) {
            nome.Port.cellsPush(outv, 0);
            nome.Port.cellsPush(outv, 1);
            pushText(outv, "");
            return;
        }
        nome.Port.cellsPush(outv, 1);
        nome.Port.cellsPush(outv, 1);
        pushText(outv, decisionName(nome.Annot.decide(w.reg, w.was, w.nodes, w.text, el)));
    }

    static void annotPayloadRow(nome.Port.Cells outv, nome.Port.Cells c) {
        String input = caseField(c, 0);
        nome.Port.Cells text = nome.Port.newCells();
        int at = nome.Port.cellsLen(text);
        pushRunes(text, input);
        int span = nome.Port.cellsLen(text) - at;
        nome.Port.Cells w = nome.Port.newCells();
        int enc = nome.Annot.writePayload(w, text, at, span, 0);
        String written = runeText(w, 0, nome.Port.cellsLen(w));

        int wat = nome.Port.cellsLen(text);
        pushRunes(text, written);
        int wspan = nome.Port.cellsLen(text) - wat;
        nome.Port.Cells back = nome.Port.newCells();
        int ok = nome.Annot.readPayload(back, text, wat, wspan);

        nome.Port.cellsPush(outv, enc);
        nome.Port.cellsPush(outv, ok);
        nome.Port.cellsPush(outv, 2);
        pushText(outv, written);
        pushText(outv, ok == 1 ? runeText(back, 0, nome.Port.cellsLen(back)) : "");
    }

    // An arena run as text -- CODE POINTS.
    static String runeText(nome.Port.Cells c, int at, int span) {
        StringBuilder sb = new StringBuilder();
        for (int i = at; i < at + span; i++) appendCp(sb, nome.Port.cellsAt(c, i));
        return sb.toString();
    }

    static void pushText(nome.Port.Cells c, String s) {
        byte[] b = utf8(s);
        nome.Port.cellsPush(c, b.length);
        for (byte by : b) nome.Port.cellsPush(c, by & 0xff);
    }

    // ------------------------------------------------------------- the rows

    interface Between { int at(nome.Port.Cells text, int at); }
    interface Count { int of(nome.Port.Cells text); }

    static void boundaryRow(nome.Port.Cells outv, nome.Port.Cells c,
                            Between between, Count count) {
        List<Integer> cps = caseCells(c, 0);
        nome.Port.Cells text = nome.Port.newCells();
        for (int cp : cps) nome.Port.cellsPush(text, cp);
        nome.Port.cellsPush(outv, count == null ? -1 : count.of(text));
        nome.Port.cellsPush(outv, cps.size() + 1);
        for (int i = -1; i < cps.size(); i++) nome.Port.cellsPush(outv, between.at(text, i));
    }

    static void normalizeRow(nome.Port.Cells outv, nome.Port.Cells c) {
        nome.Port.Cells inp = nome.Port.newCells();
        nome.Port.Cells buf = nome.Port.newCells();
        nome.Port.Cells tmp = nome.Port.newCells();
        nome.Port.cellsPush(outv, 20);
        for (int col = 0; col < 5; col++) {
            List<Integer> cps = caseCells(c, col);
            for (int form = 0; form < 4; form++) {
                nome.Port.cellsDrop(inp, 0);
                for (int cp : cps) nome.Port.cellsPush(inp, cp);
                if (form == 0) nome.Normalize.nzNfc(inp, buf, tmp);
                else if (form == 1) nome.Normalize.nzNfd(inp, buf, tmp);
                else if (form == 2) nome.Normalize.nzNfkc(inp, buf, tmp);
                else nome.Normalize.nzNfkd(inp, buf, tmp);
                int n = nome.Port.cellsLen(buf);
                nome.Port.cellsPush(outv, n);
                for (int i = 0; i < n; i++) nome.Port.cellsPush(outv, nome.Port.cellsAt(buf, i));
            }
        }
    }

    static String bytesText(nome.Port.Cells c, int at, int span) {
        if (span <= 0) return "";
        byte[] b = new byte[span];
        for (int i = 0; i < span; i++) b[i] = (byte) nome.Port.cellsAt(c, at + i);
        return fromUtf8(b);
    }

    static void urlRow(nome.Port.Cells outv, nome.Port.Cells c) {
        nome.Port.Cells o = nome.Port.newCells();
        nome.Port.Cells recs = nome.Port.newCells();
        nome.Port.Cells tmp = nome.Port.newCells();
        nome.Port.Cells inp = nome.Port.newCells();
        nome.Port.Cells i1 = nome.Port.newCells();
        nome.Port.Cells i2 = nome.Port.newCells();
        nome.Port.Cells i3 = nome.Port.newCells();
        nome.Port.Cells i4 = nome.Port.newCells();
        nome.Port.Cells i5 = nome.Port.newCells();
        java.util.function.BiFunction<String, Integer, Integer> parse = (src, bas) -> {
            int at = nome.Port.cellsLen(inp);
            byte[] b = utf8(src);
            int k = nome.Url.clean(inp, b, 0, b.length);
            return nome.Url.parse(o, recs, tmp, inp, at, at + k, bas, i1, i2, i3, i4, i5);
        };
        interface Text { String of(int r, int atF, int spanF); }
        Text text = (r, atF, spanF) -> bytesText(o,
            nome.Url.field(recs, r, atF), nome.Url.field(recs, r, spanF));

        String input = caseField(c, 0);
        int bas2 = -1;
        int nf = nome.Port.cellsAt(c, 0);
        if (nf > 1) {
            bas2 = parse.apply(caseField(c, 1), -1);
            if (nome.Url.field(recs, bas2, nome.Url.ufValid()) == 0) {
                nome.Port.cellsPush(outv, -1);
                nome.Port.cellsPush(outv, 0);
                nome.Port.cellsPush(outv, -1);
                nome.Port.cellsPush(outv, 0);
                return;
            }
        }
        int got = parse.apply(input, bas2);
        if (nome.Url.field(recs, got, nome.Url.ufValid()) != 1) {
            nome.Port.cellsPush(outv, 0);
            nome.Port.cellsPush(outv,
                nome.Url.field(recs, got, nome.Url.ufReason()) == nome.Url.rsIdna() ? 1 : 0);
            nome.Port.cellsPush(outv, -1);
            nome.Port.cellsPush(outv, 0);
            return;
        }
        nome.Port.Cells sink = nome.Port.newCells();
        nome.Url.serialize(sink, o, recs, got);
        nome.Port.cellsPush(outv, 1);
        nome.Port.cellsPush(outv, 0);
        nome.Port.cellsPush(outv, nome.Url.field(recs, got, nome.Url.ufPort()));
        nome.Port.cellsPush(outv, 8);
        pushText(outv, text.of(got, nome.Url.ufSchemeAt(), nome.Url.ufSchemeSpan()));
        pushText(outv, text.of(got, nome.Url.ufUserAt(), nome.Url.ufUserSpan()));
        pushText(outv, text.of(got, nome.Url.ufPassAt(), nome.Url.ufPassSpan()));
        pushText(outv, text.of(got, nome.Url.ufHostAt(), nome.Url.ufHostSpan()));
        pushText(outv, text.of(got, nome.Url.ufPathAt(), nome.Url.ufPathSpan()));
        pushText(outv, text.of(got, nome.Url.ufQueryAt(), nome.Url.ufQuerySpan()));
        pushText(outv, text.of(got, nome.Url.ufFragAt(), nome.Url.ufFragSpan()));
        pushText(outv, bytesText(sink, 0, nome.Port.cellsLen(sink)));
    }

    // THE HOST SPELLS THE NAME AND KIN OWNS THE CODE -- D518's division.
    static int bidiClass(String name) {
        switch (name) {
            case "L": return nome.Bidi.bcL();
            case "R": return nome.Bidi.bcR();
            case "AL": return nome.Bidi.bcAl();
            case "EN": return nome.Bidi.bcEn();
            case "ES": return nome.Bidi.bcEs();
            case "ET": return nome.Bidi.bcEt();
            case "AN": return nome.Bidi.bcAn();
            case "CS": return nome.Bidi.bcCs();
            case "NSM": return nome.Bidi.bcNsm();
            case "BN": return nome.Bidi.bcBn();
            case "B": return nome.Bidi.bcB();
            case "S": return nome.Bidi.bcS();
            case "WS": return nome.Bidi.bcWs();
            case "ON": return nome.Bidi.bcOn();
            case "LRE": return nome.Bidi.bcLre();
            case "LRO": return nome.Bidi.bcLro();
            case "RLE": return nome.Bidi.bcRle();
            case "RLO": return nome.Bidi.bcRlo();
            case "PDF": return nome.Bidi.bcPdf();
            case "LRI": return nome.Bidi.bcLri();
            case "RLI": return nome.Bidi.bcRli();
            case "FSI": return nome.Bidi.bcFsi();
            case "PDI": return nome.Bidi.bcPdi();
        }
        die("unknown bidi class " + name);
        return -1;
    }

    static void bidiRow(nome.Port.Cells outv, nome.Port.Cells c, boolean chars) {
        List<Integer> classes = new ArrayList<>();
        nome.Port.Cells cps = nome.Port.newCells();
        if (chars) {
            for (int cp : caseCells(c, 0)) {
                nome.Port.cellsPush(cps, cp);
                classes.add(nome.Bidi.bcClass(cp));
            }
        } else {
            for (String w : fields(caseField(c, 0))) classes.add(bidiClass(w));
        }
        int n = classes.size();
        nome.Port.Cells types = nome.Port.newCells();
        for (int t : classes) nome.Port.cellsPush(types, t);
        int para = caseCells(c, 1).get(0);
        if (para < 0) para = nome.Bidi.bdParagraphLevel(types, 0, n);
        nome.Port.Cells levels = nome.Port.newCells();
        for (int i = 0; i < n; i++) nome.Port.cellsPush(levels, para);
        nome.Bidi.bdResolve(types, levels, nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(), cps, para);
        List<Integer> vis = new ArrayList<>();
        nome.Port.Cells subLevels = nome.Port.newCells();
        nome.Port.cellsPush(outv, para);
        nome.Port.cellsPush(outv, n);
        for (int i = 0; i < n; i++) {
            if (nome.Bidi.bcRemovedByX9(classes.get(i)) == 1) {
                nome.Port.cellsPush(outv, -1);
                continue;
            }
            int v = nome.Port.cellsAt(levels, i);
            nome.Port.cellsPush(outv, v);
            nome.Port.cellsPush(subLevels, v);
            vis.add(i);
        }
        nome.Port.Cells order = nome.Port.newCells();
        int cnt = nome.Bidi.bdReorder(subLevels, order, 0, vis.size());
        nome.Port.cellsPush(outv, cnt);
        for (int i = 0; i < cnt; i++) nome.Port.cellsPush(outv, vis.get(nome.Port.cellsAt(order, i)));
    }

    static int wmTerm(String name) {
        switch (name) {
            case "block-size": return nome.Wm.lgBlockSize();
            case "inline-size": return nome.Wm.lgInlineSize();
            case "block-start": return nome.Wm.lgBlockStart();
            case "block-end": return nome.Wm.lgBlockEnd();
            case "inline-start": return nome.Wm.lgInlineStart();
            case "inline-end": return nome.Wm.lgInlineEnd();
            case "over": return nome.Wm.lgOver();
            case "under": return nome.Wm.lgUnder();
            case "line-left": return nome.Wm.lgLineLeft();
            case "line-right": return nome.Wm.lgLineRight();
        }
        die("unknown writing-mode term " + name);
        return -1;
    }

    static int wmMode(String name) {
        switch (name) {
            case "horizontal-tb": return nome.Wm.wmHorizontalTb();
            case "vertical-rl": return nome.Wm.wmVerticalRl();
            case "sideways-rl": return nome.Wm.wmSidewaysRl();
            case "vertical-lr": return nome.Wm.wmVerticalLr();
            case "sideways-lr": return nome.Wm.wmSidewaysLr();
        }
        die("unknown writing mode " + name);
        return -1;
    }

    static int wmDir(String name) {
        return name.equals("rtl") ? nome.Wm.wmRtl() : nome.Wm.wmLtr();
    }

    static void wmRow(nome.Port.Cells outv, nome.Port.Cells c) {
        String term = caseField(c, 0);
        String mode = caseField(c, 1);
        String dir = caseField(c, 2);
        int t = wmTerm(term), m = wmMode(mode), d = wmDir(dir);
        int code = nome.Wm.wmPhysical(t, m, d);
        nome.Port.cellsPush(outv, code);
        if (t < nome.Wm.lgBlockStart()) {
            nome.Port.cellsPush(outv, -1);
        } else {
            int lines = t >= nome.Wm.lgOver() ? 1 : 0;
            int back = nome.Wm.wmLogical(code, m, d, lines);
            nome.Port.cellsPush(outv, back == t ? 1 : 0);
        }
        nome.Port.cellsPush(outv, nome.Wm.wmVertical(m));
    }

    static void logicalRow(nome.Port.Cells outv, nome.Port.Cells c) {
        String prop = caseField(c, 0);
        String mode = caseField(c, 1);
        String dir = caseField(c, 2);
        byte[] pb = utf8(prop);
        int row = nome.Logical.lgFind(pb, 0, pb.length);
        if (row < 0) {
            nome.Port.cellsPush(outv, 0);
            nome.Port.cellsPush(outv, 0);
            return;
        }
        int m = wmMode(mode), d = wmDir(dir);
        int at = nome.Logical.lgPhysicalName(row, m, d);
        int n = nome.Logical.lgPhysicalLen(row, m, d);
        nome.Port.cellsPush(outv, 1);
        nome.Port.cellsPush(outv, 1);
        nome.Port.cellsPush(outv, n);
        for (int i = 0; i < n; i++) nome.Port.cellsPush(outv, nome.Logical.lgNameByte(at + i));
    }

    static void docurlRow(nome.Port.Cells outv, nome.Port.Cells c) {
        String html = caseField(c, 0);
        String cfg = caseField(c, 1);
        nome.Port.Cells nodes = nome.Port.newCells();
        nome.Port.Cells attrs = nome.Port.newCells();
        nome.Port.Cells text = nome.Port.newCells();
        int root = nome.Tree.build(utf8(html), nodes, attrs, text,
            nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells());
        nome.Port.Cells o = nome.Port.newCells();
        nome.Port.Cells recs = nome.Port.newCells();
        nome.Port.Cells tmp = nome.Port.newCells();
        nome.Port.Cells inp = nome.Port.newCells();
        nome.Port.Cells i1 = nome.Port.newCells();
        nome.Port.Cells i2 = nome.Port.newCells();
        nome.Port.Cells i3 = nome.Port.newCells();
        nome.Port.Cells i4 = nome.Port.newCells();
        nome.Port.Cells i5 = nome.Port.newCells();
        byte[] cb = utf8(cfg);
        int n = nome.Url.clean(inp, cb, 0, cb.length);
        int config = nome.Url.parse(o, recs, tmp, inp, 0, n, -1, i1, i2, i3, i4, i5);
        if (nome.Url.field(recs, config, nome.Url.ufValid()) != 1) {
            nome.Port.cellsPush(outv, 0);
            nome.Port.cellsPush(outv, 0);
            return;
        }
        int r = nome.Docurl.documentBase(o, recs, tmp, inp, nodes, attrs, text,
            root, config, i1, i2, i3, i4, i5);
        nome.Port.Cells sink = nome.Port.newCells();
        nome.Url.serialize(sink, o, recs, r);
        nome.Port.cellsPush(outv, 1);
        nome.Port.cellsPush(outv, 1);
        pushText(outv, bytesText(sink, 0, nome.Port.cellsLen(sink)));
    }

    // ------------------------------------------------------ the tree walk

    static final class TWalk {
        nome.Port.Cells nodes = nome.Port.newCells();
        nome.Port.Cells attrs = nome.Port.newCells();
        nome.Port.Cells text = nome.Port.newCells();
        nome.Port.Cells slotof = nome.Port.newCells();
        nome.Port.Cells out = nome.Port.newCells();
        int n;

        int field(int nd, int f) { return nome.Dom.nodeAt(nodes, nd, f); }

        String str(int at, int span) {
            if (span <= 0) return "";
            return runeText(text, at, span);
        }

        void marker(int depth) {
            nome.Port.cellsPush(out, depth);
            nome.Port.cellsPush(out, 7);
            for (int i = 0; i < 4; i++) nome.Port.cellsPush(out, 0);
            for (int i = 0; i < 4; i++) pushText(out, "");
            nome.Port.cellsPush(out, -1);
            nome.Port.cellsPush(out, -1);
            n++;
        }

        void self(int nd, int depth) {
            int kind = field(nd, nome.Dom.nfKind());
            if (kind == nome.Dom.nkDocument()) return;
            int cls = treeClass(kind);
            if (cls < 0) return;
            List<Object[]> as = new ArrayList<>();
            if (cls == 0) {
                for (int a = field(nd, nome.Dom.nfAttrs()); a >= 0;
                     a = nome.Dom.attrAt(attrs, a, nome.Dom.afNext())) {
                    int ans = treeAttrNs(nome.Dom.attrAt(attrs, a, nome.Dom.afNs()));
                    String nm = str(nome.Dom.attrAt(attrs, a, nome.Dom.afName()),
                                    nome.Dom.attrAt(attrs, a, nome.Dom.afNameSpan()));
                    String vv = str(nome.Dom.attrAt(attrs, a, nome.Dom.afValue()),
                                    nome.Dom.attrAt(attrs, a, nome.Dom.afValueSpan()));
                    as.add(new Object[] { ans, nm, vv });
                }
            }
            int mode = 0, flags = 0;
            if (cls == 6) {
                if (field(nd, nome.Dom.nfShadowMode()) == nome.Dom.srClosed()) mode = 1;
                int raw = field(nd, nome.Dom.nfShadowFlags());
                int[] bits = { nome.Dom.srDelegatesFocus(), nome.Dom.srSerializable(),
                               nome.Dom.srClonable(), nome.Dom.srManualSlots(),
                               nome.Dom.srScopedRegistry() };
                for (int i = 0; i < bits.length; i++) {
                    if ((raw & bits[i]) != 0) flags |= 1 << i;
                }
            }
            String pub = "", sys = "", data = "";
            int pubSpan = -1, sysSpan = -1;
            if (cls == 3) {
                pubSpan = field(nd, nome.Dom.nfPublicSpan());
                sysSpan = field(nd, nome.Dom.nfSystemSpan());
                pub = str(field(nd, nome.Dom.nfPublic()), pubSpan);
                sys = str(field(nd, nome.Dom.nfSystem()), sysSpan);
            }
            if (cls == 4) {
                data = str(field(nd, nome.Dom.nfData()), field(nd, nome.Dom.nfDataSpan()));
            }
            nome.Port.cellsPush(out, depth);
            nome.Port.cellsPush(out, cls);
            nome.Port.cellsPush(out, treeNs(field(nd, nome.Dom.nfNs())));
            nome.Port.cellsPush(out, as.size());
            nome.Port.cellsPush(out, mode);
            nome.Port.cellsPush(out, flags);
            pushText(out, str(field(nd, nome.Dom.nfStart()), field(nd, nome.Dom.nfSpan())));
            pushText(out, pub);
            pushText(out, sys);
            pushText(out, data);
            nome.Port.cellsPush(out, pubSpan);
            nome.Port.cellsPush(out, sysSpan);
            for (Object[] a : as) {
                nome.Port.cellsPush(out, (Integer) a[0]);
                pushText(out, (String) a[1]);
                pushText(out, (String) a[2]);
            }
            n++;
        }

        List<Integer> assignedTo(int slot) {
            List<Integer> outv = new ArrayList<>();
            if (nome.Slots.slotOf(slotof, slot) != -1) return outv;
            int root = slot;
            while (root >= 0 && field(root, nome.Dom.nfKind()) != nome.Dom.nkShadow()) {
                root = field(root, nome.Dom.nfParent());
            }
            if (root < 0) return outv;
            int host = field(root, nome.Dom.nfParent());
            if (host < 0) return outv;
            for (int c = nome.Dom.firstChild(nodes, host); c >= 0; c = field(c, nome.Dom.nfNext())) {
                if (nome.Slots.slotOf(slotof, c) == slot) outv.add(c);
            }
            return outv;
        }

        void walk(int nd, int depth) {
            self(nd, depth);
            if (field(nd, nome.Dom.nfKind()) == nome.Dom.nkElement()) {
                List<Integer> kids = assignedTo(nd);
                if (kids.size() > 0) {
                    marker(depth + 1);
                    for (int k : kids) walk(k, depth + 2);
                }
            }
            int next = depth;
            if (field(nd, nome.Dom.nfKind()) != nome.Dom.nkDocument()) next++;
            int sh = field(nd, nome.Dom.nfShadow());
            if (sh >= 0) walk(sh, next);
            for (int c = nome.Dom.firstChild(nodes, nd); c >= 0; c = field(c, nome.Dom.nfNext())) {
                walk(c, next);
            }
        }

        void flatWalk(int nd, int depth) {
            if (field(nd, nome.Dom.nfKind()) != nome.Dom.nkDocument()) {
                self(nd, depth);
                depth++;
            }
            nome.Port.Cells kids = nome.Port.newCells();
            nome.Port.Cells stack = nome.Port.newCells();
            int got = nome.Flat.flatChildren(kids, stack, nodes, slotof, nd);
            for (int i = 0; i < got; i++) flatWalk(nome.Port.cellsAt(kids, i), depth);
        }
    }

    static int treeNs(int ns) {
        if (ns == nome.Dom.nsMathml()) return 1;
        if (ns == nome.Dom.nsSvg()) return 2;
        return 0;
    }

    static int treeAttrNs(int ns) {
        if (ns == nome.Dom.anXlink()) return 1;
        if (ns == nome.Dom.anXml()) return 2;
        if (ns == nome.Dom.anXmlns()) return 3;
        return 0;
    }

    static int treeClass(int kind) {
        if (kind == nome.Dom.nkElement()) return 0;
        if (kind == nome.Dom.nkText()) return 1;
        if (kind == nome.Dom.nkComment()) return 2;
        if (kind == nome.Dom.nkDoctype()) return 3;
        if (kind == nome.Dom.nkPi()) return 4;
        if (kind == nome.Dom.nkFragment()) return 5;
        if (kind == nome.Dom.nkShadow()) return 6;
        return -1;
    }

    static int[] treeContext(String spec) {
        int space = nome.Dom.nsHtml();
        String name = spec;
        int i = spec.indexOf(' ');
        if (i >= 0) {
            String a = spec.substring(0, i);
            name = spec.substring(i + 1);
            if (a.equals("svg")) space = nome.Dom.nsSvg();
            else if (a.equals("math")) space = nome.Dom.nsMathml();
        }
        byte[] nb = utf8(name);
        return new int[] { nome.Tags.tagIdBlob(nb, 0, nb.length), space };
    }

    static int treeMode(int tag, int space) {
        if (space != nome.Dom.nsHtml()) return 0;
        if (tag == nome.Tags.tagTitle() || tag == nome.Tags.tagTextarea()) return 1;
        if (tag == nome.Tags.tagStyle() || tag == nome.Tags.tagXmp()
            || tag == nome.Tags.tagIframe() || tag == nome.Tags.tagNoembed()
            || tag == nome.Tags.tagNoframes()) return 2;
        if (tag == nome.Tags.tagScript()) return 3;
        if (tag == nome.Tags.tagPlaintext()) return 4;
        return 0;
    }

    static void annotDocBlank(nome.Port.Cells outv, int found) {
        nome.Port.cellsPush(outv, found);
        nome.Port.cellsPush(outv, 0);
        nome.Port.cellsPush(outv, 0);
        nome.Port.cellsPush(outv, 1);
        pushText(outv, "");
    }

    static void annotDocRow(nome.Port.Cells outv, nome.Port.Cells c) {
        String html = caseField(c, 0);
        String on = caseField(c, 1);
        nome.Port.Cells nodes = nome.Port.newCells();
        nome.Port.Cells attrs = nome.Port.newCells();
        nome.Port.Cells text = nome.Port.newCells();
        int root = nome.Tree.build(utf8(html), nodes, attrs, text,
            nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells());
        nome.Port.cellsPush(outv, nome.Annot.countRegistry(nodes, text, root));
        if (on.isEmpty()) { annotDocBlank(outv, 1); return; }
        int del = byIdIn(nodes, attrs, text, on);
        if (del < 0) { annotDocBlank(outv, 0); return; }
        int ann = nome.Annot.expandedAt(nodes, text, del);
        if (ann < 0) { annotDocBlank(outv, 1); return; }
        int at = nome.Annot.commentAt(nodes, ann);
        int span = nome.Annot.commentLen(nodes, ann);
        nome.Port.Cells dw = nome.Port.newCells();
        int ok = nome.Annot.readPayload(dw, text,
            nome.Annot.payloadAt(text, at, span), nome.Annot.payloadLen(span));
        nome.Port.cellsPush(outv, 1);
        nome.Port.cellsPush(outv, 1);
        nome.Port.cellsPush(outv, ok);
        nome.Port.cellsPush(outv, 1);
        pushText(outv, runeText(dw, 0, nome.Port.cellsLen(dw)));
    }

    // Plays the EMBEDDER for `test/annot`'s `runs`.
    static final class Answer {
        int flags;
        byte[] shadow = new byte[0];
        byte[] kids = new byte[0];
        byte[] state = new byte[0];
    }

    static Answer expanderAnswer(nome.Port.Cells nodes, nome.Port.Cells attrs,
                                 nome.Port.Cells text, int el) {
        Answer an = new Answer();
        for (int a = nome.Dom.nodeAt(nodes, el, nome.Dom.nfAttrs()); a >= 0;
             a = nome.Dom.attrAt(attrs, a, nome.Dom.afNext())) {
            String nm = attrName(attrs, text, a);
            byte[] v = utf8(attrValue(attrs, text, a));
            if (nm.equals("data-shadow")) {
                an.flags |= nome.Expand.xaShadow();
                an.shadow = v;
            } else if (nm.equals("data-children")) {
                an.flags |= nome.Expand.xaChildren();
                an.kids = v;
            } else if (nm.equals("data-state")) {
                an.flags |= nome.Expand.xaState();
                an.state = v;
            }
        }
        return an;
    }

    static int docElement(nome.Port.Cells nodes, int root) {
        for (int c = nome.Dom.firstChild(nodes, root); c >= 0;
             c = nome.Dom.nodeAt(nodes, c, nome.Dom.nfNext())) {
            if (nome.Dom.nodeAt(nodes, c, nome.Dom.nfKind()) == nome.Dom.nkElement()) return c;
        }
        return root;
    }

    static void copyInto(nome.Port.Cells outv, nome.Port.Cells body) {
        for (int i = 0; i < nome.Port.cellsLen(body); i++) {
            nome.Port.cellsPush(outv, nome.Port.cellsAt(body, i));
        }
    }

    static void annotRunRow(nome.Port.Cells outv, nome.Port.Cells c) {
        String html = caseField(c, 0);
        String spec = caseField(c, 1);
        AnnotWorld w = annotSetup(html, spec);
        nome.Port.Cells state = nome.Port.newCells();
        nome.Expand.xdInit(state, w.root);
        nome.Port.Cells stack = nome.Port.newCells();
        nome.Port.Cells st = nome.Port.newCells();
        nome.Port.Cells afe = nome.Port.newCells();
        nome.Port.Cells toks = nome.Port.newCells();
        int runs = 0;
        while (runs < 64) {
            int el = nome.Expand.xdNext(state, w.reg, w.was, w.nodes, w.text);
            if (el < 0) break;
            runs++;
            Answer an = expanderAnswer(w.nodes, w.attrs, w.text, el);
            nome.Expand.xdApply(state, w.nodes, w.attrs, w.text, stack, st,
                afe, toks, nome.Port.newCells(), el, an.flags, an.shadow,
                an.kids, an.state);
        }
        TWalk tw = new TWalk();
        tw.nodes = w.nodes;
        tw.attrs = w.attrs;
        tw.text = w.text;
        tw.out = nome.Port.newCells();
        tw.n = 0;
        tw.walk(docElement(w.nodes, w.root), 0);
        nome.Port.cellsPush(outv, runs);
        nome.Port.cellsPush(outv, tw.n);
        copyInto(outv, tw.out);
    }

    static void annotCycleRow(nome.Port.Cells outv, nome.Port.Cells c) {
        String html = caseField(c, 0);
        String spec = caseField(c, 1);
        String force = caseField(c, 2);
        AnnotWorld w = annotSetup(html, spec);
        int cel = byIdIn(w.nodes, w.attrs, w.text, force);
        if (cel < 0) {
            nome.Port.cellsPush(outv, 0);
            nome.Port.cellsPush(outv, 0);
            nome.Port.cellsPush(outv, 0);
            return;
        }
        nome.Port.Cells state = nome.Port.newCells();
        nome.Expand.xdInit(state, w.root);
        nome.Expand.xdNext(state, w.reg, w.was, w.nodes, w.text);
        int got = nome.Expand.xdForce(state, w.reg, w.was, w.nodes, w.text, cel);
        int cn = nome.Expand.xdDepth(state);
        nome.Port.cellsPush(outv, 1);
        nome.Port.cellsPush(outv, got == nome.Expand.xdCycle() ? 1 : 0);
        nome.Port.cellsPush(outv, cn);
        for (int i = 0; i < cn; i++) pushText(outv, annotIdOf(w, nome.Expand.xdAt(state, i)));
    }

    static void annotApplyRow(nome.Port.Cells outv, nome.Port.Cells c) {
        String html = caseField(c, 0);
        String on = caseField(c, 1);
        int parts = caseCells(c, 2).get(0);
        String shadow = caseField(c, 3);
        String kids = caseField(c, 4);
        String state = caseField(c, 5);

        TWalk w = new TWalk();
        nome.Port.Cells stack = nome.Port.newCells();
        nome.Port.Cells st = nome.Port.newCells();
        nome.Port.Cells afe = nome.Port.newCells();
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Tree.build(utf8(html), w.nodes, w.attrs, w.text, stack, st, afe, toks);
        int ael = byIdIn(w.nodes, w.attrs, w.text, on);
        if (ael < 0) {
            nome.Port.cellsPush(outv, 0);
            nome.Port.cellsPush(outv, 0);
            return;
        }
        int flags = 0;
        byte[] sh = new byte[0], kd = new byte[0], stt = new byte[0];
        if ((parts & 1) != 0) {
            flags |= nome.Expand.xaShadow();
            sh = utf8(shadow);
        }
        if ((parts & 2) != 0) {
            flags |= nome.Expand.xaChildren();
            kd = utf8(kids);
        }
        if ((parts & 4) != 0) {
            flags |= nome.Expand.xaState();
            stt = utf8(state);
        }
        nome.Expand.applyAnswer(w.nodes, w.attrs, w.text, nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), ael, flags, sh, kd, stt);

        w.out = nome.Port.newCells();
        w.n = 0;
        w.walk(ael, 0);
        nome.Port.cellsPush(outv, 1);
        nome.Port.cellsPush(outv, w.n);
        copyInto(outv, w.out);
    }

    static void treeRow(nome.Port.Cells outv, nome.Port.Cells c) {
        String html = caseField(c, 0);
        String ctx = caseField(c, 1);
        TWalk w = new TWalk();
        byte[] b = utf8(html);
        nome.Port.Cells stack = nome.Port.newCells();
        nome.Port.Cells st = nome.Port.newCells();
        nome.Port.Cells afe = nome.Port.newCells();
        nome.Port.Cells toks = nome.Port.newCells();
        int root;
        if (ctx.isEmpty()) {
            root = nome.Tree.build(b, w.nodes, w.attrs, w.text, stack, st, afe, toks);
        } else {
            int[] ts = treeContext(ctx);
            root = nome.Tree.buildFragment(b, w.nodes, w.attrs, w.text, stack, st,
                afe, toks, ts[0], ts[1], treeMode(ts[0], ts[1]), 0);
        }
        nome.Slots.assign(w.slotof, w.nodes, w.attrs, w.text);

        w.out = nome.Port.newCells();
        w.n = 0;
        if (ctx.isEmpty()) {
            w.walk(root, 0);
        } else {
            for (int k = nome.Dom.firstChild(w.nodes, root); k >= 0; k = w.field(k, nome.Dom.nfNext())) {
                w.walk(k, 0);
            }
        }
        int ntree = w.n;
        nome.Port.Cells body = w.out;
        w.out = nome.Port.newCells();
        w.n = 0;
        w.flatWalk(root, 0);
        int nflat = w.n;
        nome.Port.Cells flatBody = w.out;

        nome.Port.cellsPush(outv, ntree);
        copyInto(outv, body);
        nome.Port.cellsPush(outv, nflat);
        copyInto(outv, flatBody);
    }

    static void tokenRow(nome.Port.Cells outv, nome.Port.Cells c) {
        String src = caseField(c, 0);
        int mode = caseCells(c, 1).get(0);
        String tag = caseField(c, 2);
        nome.Port.Cells s = nome.Port.newCells();
        nome.Tokens.tokenizeIn(s, utf8(src), mode, utf8(tag));
        int n = nome.Port.cellsLen(s);
        nome.Port.cellsPush(outv, n);
        copyInto(outv, s);
    }

    // The id of an element, "" for none -- the selector rows' `idOf`.
    static String idOf(nome.Port.Cells nodes, nome.Port.Cells attrs,
                       nome.Port.Cells text, int n) {
        if (n < 0) return "";
        for (int a = nome.Dom.nodeAt(nodes, n, nome.Dom.nfAttrs()); a >= 0;
             a = nome.Dom.attrAt(attrs, a, nome.Dom.afNext())) {
            if (attrName(attrs, text, a).equals("id")) return attrValue(attrs, text, a);
        }
        return "";
    }

    // THE DOCUMENT ELEMENT IS THE ROOT FOR `:root`, and it is the LAST
    // element child rather than the first -- `driver.go` says why.
    static int lastDocElement(nome.Port.Cells nodes, int root) {
        int docEl = -1;
        for (int k = nome.Dom.firstChild(nodes, root); k >= 0;
             k = nome.Dom.nodeAt(nodes, k, nome.Dom.nfNext())) {
            if (nome.Dom.nodeAt(nodes, k, nome.Dom.nfKind()) == nome.Dom.nkElement()) docEl = k;
        }
        return docEl;
    }

    static void selectorRow(nome.Port.Cells outv, nome.Port.Cells c) {
        String html = caseField(c, 0);
        String sel = caseField(c, 1);
        nome.Port.Cells nodes = nome.Port.newCells();
        nome.Port.Cells attrs = nome.Port.newCells();
        nome.Port.Cells text = nome.Port.newCells();
        nome.Port.Cells slotof = nome.Port.newCells();
        int root = nome.Tree.build(utf8(html), nodes, attrs, text,
            nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells());
        nome.Slots.assign(slotof, nodes, attrs, text);

        byte[] sb = utf8(sel);
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, sb);
        nome.Port.Cells prog = nome.Port.newCells();
        if (nome.Selectors.parseSelector(prog, sb, toks) < 0) {
            nome.Port.cellsPush(outv, 0);
            nome.Port.cellsPush(outv, 0);
            return;
        }
        int docEl = lastDocElement(nodes, root);
        nome.Port.Cells bounds = nome.Port.newCells();
        nome.Port.Cells reg = nome.Port.newCells();
        List<String> ids = new ArrayList<>();
        List<Integer> stack = new ArrayList<>();
        stack.add(root);
        while (!stack.isEmpty()) {
            int n = stack.remove(stack.size() - 1);
            if (nome.Dom.nodeAt(nodes, n, nome.Dom.nfKind()) == nome.Dom.nkElement()) {
                if (nome.Selectors.matches(nodes, attrs, text, sb, toks, prog,
                        bounds, n, docEl, slotof, reg, -1) == 1) {
                    String id = idOf(nodes, attrs, text, n);
                    if (id.length() > 0) ids.add(id);
                }
            }
            List<Integer> kids = new ArrayList<>();
            for (int ch = nome.Dom.firstChild(nodes, n); ch >= 0;
                 ch = nome.Dom.nodeAt(nodes, ch, nome.Dom.nfNext())) {
                kids.add(ch);
            }
            for (int i = kids.size() - 1; i >= 0; i--) stack.add(kids.get(i));
        }
        nome.Port.cellsPush(outv, 1);
        nome.Port.cellsPush(outv, ids.size());
        for (String id : ids) pushText(outv, id);
    }

    static void specRow(nome.Port.Cells outv, nome.Port.Cells c) {
        String sel = caseField(c, 0);
        byte[] sb = utf8(sel);
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, sb);
        nome.Port.Cells prog = nome.Port.newCells();
        if (nome.Selectors.parseSelector(prog, sb, toks) < 0) {
            for (int i = 0; i < 4; i++) nome.Port.cellsPush(outv, 0);
            return;
        }
        int sp = nome.Selectors.specificity(prog, 0);
        nome.Port.cellsPush(outv, 1);
        nome.Port.cellsPush(outv, sp / 1048576);
        nome.Port.cellsPush(outv, (sp / 1024) % 1024);
        nome.Port.cellsPush(outv, sp % 1024);
    }

    // Every element in document order, descending into shadow roots the way
    // `ScopedRow` and `ExpandRow` do: the shadow root is pushed AFTER the
    // children, so it is visited first.
    interface Visit { void at(int n); }

    static void walkWithShadows(nome.Port.Cells nodes, int root, Visit v) {
        List<Integer> stack = new ArrayList<>();
        stack.add(root);
        while (!stack.isEmpty()) {
            int n = stack.remove(stack.size() - 1);
            if (nome.Dom.nodeAt(nodes, n, nome.Dom.nfKind()) == nome.Dom.nkElement()) v.at(n);
            List<Integer> kids = new ArrayList<>();
            for (int ch = nome.Dom.firstChild(nodes, n); ch >= 0;
                 ch = nome.Dom.nodeAt(nodes, ch, nome.Dom.nfNext())) {
                kids.add(ch);
            }
            for (int i = kids.size() - 1; i >= 0; i--) stack.add(kids.get(i));
            int sh = nome.Dom.nodeAt(nodes, n, nome.Dom.nfShadow());
            if (sh >= 0) stack.add(sh);
        }
    }

    static void scopedRow(nome.Port.Cells outv, nome.Port.Cells c) {
        String html = caseField(c, 0);
        String sel = caseField(c, 1);
        String scopeId = caseField(c, 2);
        String regSpec = caseField(c, 3);
        String detachId = caseField(c, 4);

        nome.Port.Cells nodes = nome.Port.newCells();
        nome.Port.Cells attrs = nome.Port.newCells();
        nome.Port.Cells text = nome.Port.newCells();
        nome.Port.Cells slotof = nome.Port.newCells();
        int root = nome.Tree.build(utf8(html), nodes, attrs, text,
            nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells());
        nome.Slots.assign(slotof, nodes, attrs, text);

        List<Integer> all = new ArrayList<>();
        walkWithShadows(nodes, root, all::add);
        java.util.function.ToIntFunction<String> byId = want -> {
            for (int n : all) if (idOf(nodes, attrs, text, n).equals(want)) return n;
            return -1;
        };

        nome.Port.Cells reg = nome.Port.newCells();
        buildRegistry(reg, text, regSpec);
        if (detachId.length() > 0) {
            int n = byId.applyAsInt(detachId);
            if (n >= 0) nome.Dom.detach(nodes, n);
        }

        byte[] sb = utf8(sel);
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, sb);
        nome.Port.Cells prog = nome.Port.newCells();
        if (nome.Selectors.parseSelector(prog, sb, toks) < 0) {
            nome.Port.cellsPush(outv, 0);
            nome.Port.cellsPush(outv, 0);
            return;
        }
        int scope = -1;
        if (scopeId.length() > 0) {
            int host = byId.applyAsInt(scopeId);
            if (host >= 0) scope = nome.Dom.nodeAt(nodes, host, nome.Dom.nfShadow());
        }
        int docEl = lastDocElement(nodes, root);
        nome.Port.Cells bounds = nome.Port.newCells();
        List<String> ids = new ArrayList<>();
        for (int n : all) {
            if (nome.Selectors.matches(nodes, attrs, text, sb, toks, prog,
                    bounds, n, docEl, slotof, reg, scope) == 1) {
                String id = idOf(nodes, attrs, text, n);
                if (id.length() > 0) ids.add(id);
            }
        }
        nome.Port.cellsPush(outv, 1);
        nome.Port.cellsPush(outv, ids.size());
        for (String id : ids) pushText(outv, id);
    }

    static void expandRow(nome.Port.Cells outv, nome.Port.Cells c) {
        String html = caseField(c, 0);
        String kind = caseField(c, 1);
        String fromId = caseField(c, 2);
        String sel = caseField(c, 3);
        String detachId = caseField(c, 4);

        nome.Port.Cells nodes = nome.Port.newCells();
        nome.Port.Cells attrs = nome.Port.newCells();
        nome.Port.Cells text = nome.Port.newCells();
        nome.Port.Cells slotof = nome.Port.newCells();
        int root = nome.Tree.build(utf8(html), nodes, attrs, text,
            nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells());
        nome.Slots.assign(slotof, nodes, attrs, text);

        Map<String, Integer> byId = new HashMap<>();
        walkWithShadows(nodes, root, n -> {
            String id = idOf(nodes, attrs, text, n);
            if (id.length() > 0 && !byId.containsKey(id)) byId.put(id, n);
        });
        java.util.function.ToIntFunction<String> find = want -> byId.getOrDefault(want, -1);

        if (detachId.length() > 0) {
            int n = find.applyAsInt(detachId);
            if (n >= 0) nome.Dom.detach(nodes, n);
        }
        int el = find.applyAsInt(fromId);
        if (el < 0) {
            nome.Port.cellsPush(outv, 0);
            nome.Port.cellsPush(outv, 0);
            return;
        }
        int docEl = lastDocElement(nodes, root);
        nome.Port.Cells reg = nome.Port.newCells();
        nome.Port.Cells list = nome.Port.newCells();
        List<String> named = null;
        if (kind.equals("children")) {
            nome.Expand.children(list, nodes, el);
        } else if (kind.equals("ancestors")) {
            nome.Expand.ancestors(list, nodes, el);
        } else if (kind.equals("root")) {
            int n = nome.Expand.rootOf(nodes, el);
            int k = nome.Dom.nodeAt(nodes, n, nome.Dom.nfKind());
            if (k == nome.Dom.nkDocument()) {
                named = new ArrayList<>(Arrays.asList("document"));
            } else if (k == nome.Dom.nkShadow()) {
                named = new ArrayList<>(Arrays.asList(
                    "shadow:" + idOf(nodes, attrs, text, nome.Dom.nodeAt(nodes, n, nome.Dom.nfParent()))));
            } else {
                String id = idOf(nodes, attrs, text, n);
                named = id.length() > 0 ? new ArrayList<>(Arrays.asList(id)) : new ArrayList<>();
            }
        } else if (kind.equals("live")) {
            named = nome.Expand.live(nodes, el, root) == 1
                ? new ArrayList<>(Arrays.asList(fromId)) : new ArrayList<>();
        } else if (kind.equals("closest") || kind.equals("query")) {
            byte[] sb = utf8(sel);
            nome.Port.Cells toks = nome.Port.newCells();
            nome.Csstokens.cssTokenize(toks, sb);
            nome.Port.Cells prog = nome.Port.newCells();
            if (nome.Selectors.parseSelector(prog, sb, toks) < 0) {
                nome.Port.cellsPush(outv, 0);
                nome.Port.cellsPush(outv, 0);
                return;
            }
            nome.Port.Cells bounds = nome.Port.newCells();
            if (kind.equals("closest")) {
                int n = nome.Expand.closest(nodes, attrs, text, sb, toks, prog,
                    bounds, el, docEl, slotof, reg, -1);
                String id = idOf(nodes, attrs, text, n);
                named = (n < 0 || id.length() == 0)
                    ? new ArrayList<>() : new ArrayList<>(Arrays.asList(id));
            } else {
                nome.Expand.query(list, nodes, attrs, text, sb, toks, prog,
                    bounds, el, docEl, slotof, reg, -1);
            }
        } else {
            nome.Port.cellsPush(outv, 0);
            nome.Port.cellsPush(outv, 0);
            return;
        }
        List<String> ids = named;
        if (ids == null) {
            ids = new ArrayList<>();
            for (int i = 0; i < nome.Port.cellsLen(list); i++) {
                String id = idOf(nodes, attrs, text, nome.Port.cellsAt(list, i));
                if (id.length() > 0) ids.add(id);
            }
        }
        nome.Port.cellsPush(outv, 1);
        nome.Port.cellsPush(outv, ids.size());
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
        nome.Port.Cells inCells = cellsOf(new String(System.in.readAllBytes(), StandardCharsets.UTF_8));
        int rows = nome.Bundle.bnCount(inCells, nome.Bundle.scCase());
        if (rows < 0) die("stdin is not a bundle");
        StringBuilder sb = new StringBuilder();
        nome.Bundle.bnBegin(sb, rows);
        nome.Port.Cells c2 = nome.Port.newCells();
        // A CURSOR AND NOT AN ORDINAL -- D584.
        for (int at = nome.Bundle.bnCursor(inCells); at >= 0; at = nome.Bundle.bnStep(inCells, at)) {
            if (nome.Bundle.bnKindAt(inCells, at) != nome.Bundle.scCase()) continue;
            nome.Bundle.bnLoadAt(c2, inCells, at);
            nome.Port.Cells outv = nome.Port.newCells();
            switch (kind) {
                case "urls": urlRow(outv, c2); break;
                case "graphemes":
                    boundaryRow(outv, c2, nome.Graphemes::grBreakBetween, nome.Graphemes::grCount); break;
                case "words":
                    boundaryRow(outv, c2, nome.Words::wbBreakBetween, nome.Words::wbCount); break;
                case "linebreak":
                    boundaryRow(outv, c2, nome.Linebreak::lbBreakBetween, null); break;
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
            nome.Bundle.bnSection(sb, nome.Bundle.scAnswer(), outv);
        }
        PrintStream out = new PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.out), false, "UTF-8");
        out.print(sb);
        out.flush();
    }
}
