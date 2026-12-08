// The JVM arm of the settings scenario. See `kin/scripts/settings`.
public class Main {
    interface Body { void run(); }

    static String caught(Body b) {
        try {
            b.run();
            return "no refusal";
        } catch (RuntimeException e) {
            return e.getMessage();
        }
    }

    static String fnv(byte[] b) {
        int h = (int) 2166136261L;
        for (byte c : b) { h ^= (c & 0xff); h *= 16777619; }
        return b.length + ":" + Integer.toUnsignedString(h);
    }

    static int kindOf(String s) {
        switch (s) {
            case "font-sources": return nome.Settings.skFontSources();
            case "forms": return nome.Settings.skForms();
            case "output-format": return nome.Settings.skOutputFormat();
            case "raster-dpi": return nome.Settings.skRasterDpi();
            case "svg-text": return nome.Settings.skSvgText();
            case "prince-compat": return nome.Settings.skPrinceCompat();
        case "extensions": return nome.Settings.skExtensions();
            case "profile-part": return nome.Settings.skProfilePart();
            case "profile-level": return nome.Settings.skProfileLevel();
            case "profile-ua": return nome.Settings.skProfileUa();
            case "impose-mode": return nome.Settings.skMode();
            case "impose-up": return nome.Settings.skUp();
            case "duplex": return nome.Settings.skDuplex();
        }
        return -1;
    }

    public static void main(String[] args) {
        java.util.Locale.setDefault(java.util.Locale.ROOT);
        System.setOut(new java.io.PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.out), true, java.nio.charset.StandardCharsets.UTF_8));
        System.setErr(new java.io.PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.err), true, java.nio.charset.StandardCharsets.UTF_8));
        String arg = args[0];
        if (arg.equals("extensions-on")) {
            System.out.println(nome.Settings.skExtensionsOn());
        } else if (arg.equals("spellings")) {
            // THE EMBEDDER'S SPELLINGS, as a list four languages print identically
            // -- four languages agreeing about a table none of them owns. D809.
            String[][] said = {
                {"conformance", "PDF/A-1a"},
                {"conformance", "PDF/A-2a"},
                {"conformance", "PDF/A-3u"},
                {"conformance", "none"},
                {"pdf-ua", "yes"},
                {"pdf-ua", "no"},
                {"duplex", "simplex"},
                {"duplex", "flip-short-edge"},
                {"duplex", "flip-long-edge"},
                {"imposition", "cut"},
                {"imposition", "fold"},
                {"extensions", "on"},
                {"extensions", "off"},
                {"n-up", "1"},
                {"n-up", "4"},
                {"n-up", "64"},
        {"font-sources", "bundled"},
        {"forms", "static"},
        {"forms", "interactive"},
        {"output-format", "png"},
        {"output-format", "svg"},
        {"raster-dpi", "192"},
        {"svg-text", "outline"},
        {"prince-compat", "on"},
            };
            StringBuilder out = new StringBuilder();
            for (String[] sv : said) {
                nome.Engine.Config cfg = nome.Engine.newConfig();
                cfg.setting(sv[0], sv[1]);
                if (out.length() > 0) out.append(' ');
                out.append(sv[1]).append('=');
                // EVERY KIND AND NOT JUST THE ONE SET, because a spelling that
                // wrote the right number into the WRONG kind would read correctly.
                for (int k = 0; k < nome.Settings.skKinds(); k++) {
                    if (k > 0) out.append(',');
                    out.append(cfg.settingOf(k));
                }
            }
            System.out.println(out.toString());
        } else if (arg.equals("installed")) {
            // AN EMBEDDER'S SPELLING, READ THE WAY KIN READS IT -- see the Rust
            // arm's note.
            nome.Engine.Config cfg = nome.Engine.newConfig();
            cfg.setting("conformance", "PDF/A-3u");
            cfg.setting("pdf-ua", "yes");
            // D1499: through an engine call -- see the Rust arm.
            String pdf = new String(new nome.Engine(cfg).render("<!doctype html><html lang=en><head><title>Claim</title></head><body><p>x</p></body></html>", new nome.Medium(51200, 64000, 64000, 0, 0)), java.nio.charset.StandardCharsets.ISO_8859_1);
            System.out.println(pdf.contains("pdfaid:part>3<") && pdf.contains("pdfaid:conformance>U<") && pdf.contains("pdfuaid:part>1<") ? "claim:3U+UA1" : "claim:missing");
        } else if (arg.equals("job-pdf")) {
            // D1300: see the Go arm.
            String src = "<!doctype html><html lang=en><head><title>Job</title><meta name=\"dcterms.modified\" content=\"2025-01-31T09:30:00Z\"><style>@page{size:300px 200px;margin:20px}body{font:12px sans-serif}</style></head><body><p>Invoice total 100 EUR</p></body></html>";
            java.nio.charset.Charset u = java.nio.charset.StandardCharsets.UTF_8;
            nome.Engine.Config enc = nome.Engine.newConfig().setting("encryption", "aes-256").setting("user-password", "u")
                .setting("owner-password", "o").setting("permissions", "print,copy").setting("object-streams", "on")
                .attach("data.csv", "a,b\n1,2\n".getBytes(u), "text/csv", "Data", "Export", "");
            nome.Engine.Config fx = nome.Engine.newConfig().setting("conformance", "PDF/A-3b").setting("factur-x", "EN 16931")
                .attach("factur-x.xml", "<x/>".getBytes(u), "text/xml", "Alternative", "Invoice", "2025-01-31T09:30:00Z");
            String fixed = System.getenv("NOME_FIXED_ENTROPY");
            if (fixed != null) { enc.fixedEntropy(Long.parseLong(fixed)); fx.fixedEntropy(Long.parseLong(fixed)); }
            System.out.println(fnv(new nome.Engine(enc).render(src, new nome.Medium(51200, 64000, 64000, 0, 0))) + " "
                + fnv(new nome.Engine(fx).render(src, new nome.Medium(51200, 64000, 64000, 0, 0))));
        } else if (arg.equals("two-engines")) {
            // D1415: see the Go arm.
            String src = "<!doctype html><html><head><style>@page{size:300px 200px;margin:20px}</style></head><body><p>Secret</p></body></html>";
            nome.Medium m = new nome.Medium(51200, 64000, 64000, 0, 0);
            nome.Engine a = new nome.Engine(nome.Engine.newConfig().setting("encryption", "aes-256").setting("user-password", "u").fixedEntropy(1));
            nome.Engine b = new nome.Engine(nome.Engine.newConfig().setting("encryption", "aes-256").setting("user-password", "u").fixedEntropy(2));
            byte[] a1 = a.render(src, m), b1 = b.render(src, m), a2 = a.render(src, m);
            byte[] r1 = new nome.Engine(nome.Engine.newConfig().setting("encryption", "aes-256").setting("user-password", "u")).render(src, m);
            byte[] r2 = new nome.Engine(nome.Engine.newConfig().setting("encryption", "aes-256").setting("user-password", "u")).render(src, m);
            System.out.println(fnv(a1) + " " + fnv(b1) + " " + java.util.Arrays.equals(a1, a2) + " "
                + !java.util.Arrays.equals(a1, b1) + " " + !java.util.Arrays.equals(r1, r2));
        } else if (arg.equals("bad-attach")) {
            System.out.println(caught(() -> nome.Engine.newConfig().attach("a.txt", new byte[0], "", "Other", "", "")));
        } else if (arg.startsWith("bad-spelling-")) {
            String rest = arg.substring("bad-spelling-".length());
            int eq = rest.indexOf('=');
            final String nm = rest.substring(0, eq);
            final String vl = rest.substring(eq + 1);
            System.out.println(caught(() -> {
                nome.Engine.Config cfg = nome.Engine.newConfig();
                cfg.setting(nm, vl);
            }));        } else if (arg.equals("claim")) {
            System.out.println(nome.Settings.skClaim());
        } else if (arg.equals("ranges")) {
            StringBuilder b = new StringBuilder();
            for (int k = 0; k < nome.Settings.skKinds(); k++) {
                if (k > 0) b.append(" ");
                b.append(nome.Settings.skLeast(k)).append("..")
                 .append(nome.Settings.skMost(k));
            }
            System.out.println(b.toString());
        } else if (arg.startsWith("bad-")) {
            final int k = kindOf(arg.substring(4));
            System.out.println(caught(() -> nome.Settings.skOf(k)));
        } else {
            System.out.println(nome.Settings.skOf(kindOf(arg)));
        }
    }
}
