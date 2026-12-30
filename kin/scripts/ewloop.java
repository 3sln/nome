// The EW5 oracle's Java arm (BG2b-4b, D1970): `bb eagerwin --loop` runs
// kin/scripts/ewslice.go's loopMain first, which writes every input, whether
// the census admitted it, the windows the Go loop wrote at one and two pages,
// the decline each loop and the production render reported (D1962) and the
// whole render's PDF; this checks the same on the Java host, as
// kin/scripts/ewloop.rs does on Rust's. For an admitted input the window
// loop (`Engine.ewLoopRender`, the byte route and the size threshold set
// aside) with windows of one and of two pages writes the windows Go's did,
// declines where Go's did with Go's reason, and, where it took the document,
// writes `Engine.render`'s PDF byte for byte; for every input `render` at
// `eager-window-pages` 0 is `render` with the threshold out of reach and
// declines as Go's did; and that whole render is Go's.
package com._3sln.nome;

import java.nio.file.Files;
import java.nio.file.Path;

public class EwLoop {
    static final String BASE = "https://example.org/d/";
    static final Medium MEDIUM = new Medium(40800, 52800, 52800, Wm.wmHorizontalTb(), Wm.wmLtr());

    static Engine engine(String root, String pages) {
        Engine.Config cfg = Engine.newConfig();
        cfg.baseURL = BASE;
        cfg.resolver("https", u -> {
            if (!u.startsWith(BASE)) return Resources.Outcome.absent();
            String rel = u.substring(BASE.length());
            if (rel.isEmpty() || rel.contains("..")) return Resources.Outcome.absent();
            Path p = Path.of(root, rel.split("/"));
            try {
                return Files.isRegularFile(p) ? Resources.Outcome.found(Files.readAllBytes(p)) : Resources.Outcome.absent();
            } catch (java.io.IOException e) {
                return Resources.Outcome.absent();
            }
        });
        if (pages != null) cfg.setting("eager-window-pages", pages);
        return new Engine(cfg);
    }

    static String take() {
        int[] d = Engine.ewTakeDecline();
        return d[0] + ":" + d[1];
    }

    static String group(String name) {
        if (name.startsWith("ledger/")) return "ledger";
        if (name.startsWith("book/") || name.startsWith("realistic/")) return "book";
        if (name.startsWith("small/")) return "small";
        if (name.startsWith("block/")) return "block";
        return "tracked";
    }

    static final class Out {
        int[] windows = new int[2];
        boolean[] equal = new boolean[2];
        boolean routedEqual;
        String err = "";
        String[] declines = {"0:0", "0:0", "0:0"};
        byte[] whole;
    }

    static Out one(String path, String root, boolean admitted) {
        Out out = new Out();
        try {
            String src = new String(Files.readAllBytes(Path.of(path)), java.nio.charset.StandardCharsets.UTF_8);
            out.whole = engine(root, "1000000").render(src, MEDIUM);
            if (admitted) {
                Engine e = engine(root, null);
                for (int i = 0; i < 2; i++) {
                    take();
                    Object[] got;
                    try {
                        got = e.ewLoopRender(src, MEDIUM, i + 1);
                    } catch (RuntimeException x) {
                        out.err = "loop " + (i + 1) + ": " + x.getMessage();
                        return out;
                    }
                    out.declines[i] = take();
                    if (got == null) { out.windows[i] = 0; out.equal[i] = true; }
                    else { out.windows[i] = (Integer) got[1]; out.equal[i] = java.util.Arrays.equals((byte[]) got[0], out.whole); }
                }
            }
            take();
            byte[] routed = engine(root, "0").render(src, MEDIUM);
            out.declines[2] = take();
            out.routedEqual = java.util.Arrays.equals(routed, out.whole);
        } catch (Throwable x) {
            out.err = x.toString();
        }
        return out;
    }

    public static void main(String[] args) throws Exception {
        java.util.List<String> lines = Files.readAllLines(Path.of(args[0]), java.nio.charset.StandardCharsets.UTF_8);
        int bad = 0;
        String[] groups = {"tracked", "small", "ledger", "book", "block"};
        int[][] tally = new int[groups.length][7];
        for (String line : lines) {
            String[] f = line.split("\t", -1);
            if (f.length != 10) continue;
            String name = f[0];
            boolean admitted = f[3].equals("1");
            int[] goWindows = {Integer.parseInt(f[4]), Integer.parseInt(f[5])};
            Out o = one(f[1], f[2], admitted);
            System.out.printf("loop-java\t%s\tadmitted=%b\twindows1=%d\twindows2=%d\tequal=%b,%b\trouted=%b\t%s%n",
                name, admitted, o.windows[0], o.windows[1], o.equal[0], o.equal[1], o.routedEqual, o.err);
            int g = java.util.Arrays.asList(groups).indexOf(group(name));
            tally[g][0]++;
            if (!o.err.isEmpty()) {
                System.out.printf("FAIL java %s: %s%n", name, o.err);
                bad++;
                continue;
            }
            if (admitted) tally[g][1]++;
            for (int i = 0; i < 2; i++) {
                if (o.windows[i] != goWindows[i]) {
                    System.out.printf("FAIL java %s: the %d-page loop wrote %d windows, Go's %d%n", name, i + 1, o.windows[i], goWindows[i]);
                    bad++;
                }
                if (o.windows[i] > 0) {
                    tally[g][2 + i]++;
                    if (o.equal[i]) tally[g][4 + i]++;
                    else { System.out.printf("FAIL java %s: the %d-page windows' PDF is not render's%n", name, i + 1); bad++; }
                }
            }
            String[] what = {"1-page loop", "2-page loop", "routed render"};
            for (int i = 0; i < 3; i++) {
                if (!o.declines[i].equals(f[6 + i])) {
                    System.out.printf("FAIL java %s: the %s declined %s, Go's %s%n", name, what[i], o.declines[i], f[6 + i]);
                    bad++;
                }
            }
            byte[] go = Files.exists(Path.of(f[9])) ? Files.readAllBytes(Path.of(f[9])) : null;
            if (go == null || !java.util.Arrays.equals(go, o.whole)) {
                System.out.printf("FAIL java %s: the whole render is not Go's%n", name);
                bad++;
            }
            if (o.routedEqual) tally[g][6]++;
            else { System.out.printf("FAIL java %s: render at eager-window-pages 0 is not the whole render%n", name); bad++; }
        }
        System.out.println();
        System.out.println("summary (Java): inputs, admitted, windowed (1-page / 2-page windows), PDFs equal; production route (threshold 0) equal to whole");
        for (int g = 0; g < groups.length; g++) {
            int[] t = tally[g];
            System.out.printf("  %-8s inputs %d, admitted %d, windowed %d / %d, equal %d / %d, routed equal %d%n",
                groups[g], t[0], t[1], t[2], t[3], t[4], t[5], t[6]);
        }
        if (bad > 0) System.exit(1);
    }
}
