// The Java arm of `bb repeat` and `bb fuzz`. See `kin/scripts/repeat` and
// `repeat.go` -- the Go arm's header carries the argument for all four passes.
//
// AND ITS OUTPUT IS BYTE-IDENTICAL TO THE GO ARM'S BY CONSTRUCTION, which is the only
// reason a four-way comparison means anything: `quoted` is Go's `%q` and `hash` is
// `h*31 + byte` from 17 wrapping, and both are written out here rather than taken
// from a library that might spell them differently.
import java.util.ArrayList;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

public class Main {
    static final String CORPUS_BASE = "https://example.org/d/";

    static final class Kase {
        String name;
        String html;
        List<int[]> extraOrigin = new ArrayList<>();
        List<String> extraCss = new ArrayList<>();
        Map<String, byte[]> res = new LinkedHashMap<>();
    }

    static String quoted(String s) {
        StringBuilder b = new StringBuilder("\"");
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            if (c == '"') b.append("\\\"");
            else if (c == '\\') b.append("\\\\");
            else if (c == '\n') b.append("\\n");
            else if (c == '\t') b.append("\\t");
            else if (c == '\r') b.append("\\r");
            else if (c < 0x20 || c == 0x7f) b.append(String.format(java.util.Locale.ROOT, "\\x%02x", (int) c));
            else b.append(c);
        }
        return b.append('"').toString();
    }

    static int hash(String s) {
        int h = 17;
        byte[] bs = s.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        // `x & 0xff` BECAUSE JAVA'S `byte` IS SIGNED and Go's and Rust's are not.
        // The hash is compared ACROSS arms, so a byte read as -1 where another arm
        // reads 255 is two hashes for one document -- which is what the first
        // version did, and it made Java and C# agree with each other and with
        // neither of the others.
        for (byte x : bs) h = h * 31 + (x & 0xff);
        return h;
    }

    static byte[] unhex(String h) {
        byte[] out = new byte[h.length() / 2];
        for (int i = 0; i < out.length; i++) {
            out[i] = (byte) Integer.parseInt(h.substring(i * 2, i * 2 + 2), 16);
        }
        return out;
    }

    static List<String> props = new ArrayList<>();

    static List<Kase> read(String path) throws Exception {
        List<Kase> out = new ArrayList<>();
        List<int[]> origins = new ArrayList<>();
        List<String> csss = new ArrayList<>();
        Map<String, byte[]> res = new LinkedHashMap<>();
        String name = "";
        java.io.File f = new java.io.File(path);
        for (String raw : java.nio.file.Files.readAllLines(f.toPath(),
                java.nio.charset.StandardCharsets.UTF_8)) {
            String t = raw.trim();
            if (t.isEmpty() || t.startsWith("#")) continue;
            if (t.startsWith("props ")) {
                props = new ArrayList<>();
                for (String p : t.substring(6).trim().split("\\s+")) props.add(p);
                continue;
            }
            if (t.startsWith("case ")) { name = t.substring(5).trim(); continue; }
            if (t.startsWith("config ")) {
                String b = t.substring(7).trim();
                int sp = b.indexOf(' ');
                if (sp > 0) {
                    origins.add(new int[] { Integer.parseInt(b.substring(0, sp)) });
                    csss.add(b.substring(sp + 1));
                }
                continue;
            }
            if (t.startsWith("resource-bytes ")) {
                String b = t.substring(15).trim();
                int sp = b.indexOf(' ');
                if (sp > 0) res.put(b.substring(0, sp), unhex(b.substring(sp + 1)));
                continue;
            }
            if (t.startsWith("resource-file ")) {
                String b = t.substring(14).trim();
                int sp = b.indexOf(' ');
                if (sp > 0) {
                    res.put(b.substring(0, sp), java.nio.file.Files.readAllBytes(
                        new java.io.File(f.getParentFile(),
                                         b.substring(sp + 1)).toPath()));
                }
                continue;
            }
            if (t.startsWith("resource ")) {
                String b = t.substring(9).trim();
                int sp = b.indexOf(' ');
                if (sp > 0) {
                    res.put(b.substring(0, sp), b.substring(sp + 1)
                        .getBytes(java.nio.charset.StandardCharsets.UTF_8));
                }
                continue;
            }
            // AND A CALLBACK LINE IS SKIPPED WITH ITS CASE -- see the Go arm.
            if (t.startsWith("expander ") || t.startsWith("provider ")) continue;
            Kase k = new Kase();
            k.name = name;
            k.html = t;
            k.extraOrigin = origins;
            k.extraCss = csss;
            k.res = res;
            out.add(k);
            origins = new ArrayList<>();
            csss = new ArrayList<>();
            res = new LinkedHashMap<>();
        }
        return out;
    }

    static String answer(Kase k) {
        nome.Engine.Config cfg = nome.Engine.newConfig();
        cfg.baseURL = CORPUS_BASE;
        for (int i = 0; i < k.extraCss.size(); i++) {
            cfg.sheet(k.extraCss.get(i), k.extraOrigin.get(i)[0]);
        }
        List<String> schemes = new ArrayList<>();
        for (String u : k.res.keySet()) {
            int c = u.indexOf(':');
            if (c > 0 && !schemes.contains(u.substring(0, c))) {
                schemes.add(u.substring(0, c));
            }
        }
        schemes.sort((a,b) -> java.util.Arrays.compareUnsigned(a.getBytes(java.nio.charset.StandardCharsets.UTF_8), b.getBytes(java.nio.charset.StandardCharsets.UTF_8)));
        final Map<String, byte[]> table = k.res;
        for (String sch : schemes) {
            cfg.resolver(sch, u -> {
                byte[] b = table.get(u);
                if (b == null) return nome.Resources.Outcome.absent();
                return nome.Resources.Outcome.found(b);
            });
        }
        nome.Engine eng = new nome.Engine(cfg);
        StringBuilder b = new StringBuilder();
        nome.Document doc;
        try {
            doc = eng.expand(k.html);
        } catch (RuntimeException e) {
            return "  expand refused\n";
        }
        b.append("  resolved ").append(doc.resolve(eng)).append('\n');
        b.append("  quirks ").append(doc.quirks()).append('\n');
        b.append("  doc-element ").append(doc.documentElement()).append('\n');
        b.append("  registry-comment ").append(quoted(doc.registryComment()))
         .append('\n');
        b.append("  resource-bytes ").append(doc.resourceBytes()).append('\n');
        // AND THE BUNDLE, WHICH IS BYTES -- see the Go arm: a cascade answers values
        // and a bundle answers an ORDER as well.
        String bundle = doc.marshal();
        b.append("  bundle ").append(bundle.getBytes(
            java.nio.charset.StandardCharsets.UTF_8).length).append('\n');
        b.append("  bundle-hash ").append(hash(bundle)).append('\n');
        List<Integer> els = doc.elements();
        for (int i = 0; i < els.size(); i++) {
            int el = els.get(i);
            b.append("  ").append(i).append(' ').append(doc.tagName(el)).append('\n');
            b.append("    text = ").append(quoted(doc.childText(el))).append('\n');
            b.append("    shadow = ").append(quoted(doc.shadowText(el))).append('\n');
            for (String p : props) {
                b.append("    ").append(p).append(" = ")
                 .append(quoted(doc.value(el, p))).append('\n');
            }
        }
        return b.toString();
    }

    public static void main(String[] args) throws Exception {
        java.util.Locale.setDefault(java.util.Locale.ROOT);
        System.setOut(new java.io.PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.out), true, java.nio.charset.StandardCharsets.UTF_8));
        System.setErr(new java.io.PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.err), true, java.nio.charset.StandardCharsets.UTF_8));
        List<Kase> cases = read(args[0]);
        if (args.length > 1 && args[1].equals("dump")) {
            StringBuilder out = new StringBuilder();
            for (Kase k : cases) {
                out.append("case ").append(k.name).append('\n').append(answer(k));
            }
            out.append("ran ").append(cases.size()).append('\n');
            System.out.print(out);
            return;
        }
        Map<String, String> forward = new HashMap<>();
        for (Kase k : cases) forward.put(k.name, answer(k));
        // AND A ONCE MODE for the gate's second process -- see the Go arm's note.
        boolean once = args.length > 1 && args[1].equals("once");
        int bad = 0;
        for (Kase k : cases) {
            if (once) break;
            if (!answer(k).equals(forward.get(k.name))) {
                System.out.println("  FAIL " + k.name + " differs on a second pass");
                if (++bad > 3) break;
            }
        }
        for (int i = cases.size() - 1; i >= 0 && !once; i--) {
            Kase k = cases.get(i);
            if (!answer(k).equals(forward.get(k.name))) {
                System.out.println("  FAIL " + k.name
                    + " differs when the corpus runs backwards");
                if (++bad > 6) break;
            }
        }
        if (bad > 0) System.exit(1);
        List<String> names = new ArrayList<>(forward.keySet());
        names.sort((a,b) -> java.util.Arrays.compareUnsigned(a.getBytes(java.nio.charset.StandardCharsets.UTF_8), b.getBytes(java.nio.charset.StandardCharsets.UTF_8)));
        StringBuilder all = new StringBuilder();
        for (String n : names) all.append(n).append(forward.get(n));
        System.out.println("dump " + hash(all.toString()));
        System.out.println("ran " + cases.size());
    }
}
