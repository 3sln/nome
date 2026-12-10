// The JVM arm of the resource-registry scenario. See `kin/scripts/resources`.
package com._3sln.nome;
import com._3sln.nome.Resources;
import com._3sln.nome.Resources.Outcome;

public class Main {
    static Outcome table(String url) {
        if (url.equals("org://docs/a/b/d.txt")) return Outcome.found("delta".getBytes(java.nio.charset.StandardCharsets.UTF_8));
        if (url.equals("org://docs/a/e.txt")) return Outcome.found("eps".getBytes(java.nio.charset.StandardCharsets.UTF_8));
        if (url.equals("test:denied")) return Outcome.denied("policy");
        if (url.equals("test:gone")) return Outcome.absent();
        if (url.equals("test:boom")) return Outcome.failed("boom");
        return Outcome.absent();
    }

    public static void main(String[] args) throws Exception {
        java.util.Locale.setDefault(java.util.Locale.ROOT);
        System.setOut(new java.io.PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.out), true, java.nio.charset.StandardCharsets.UTF_8));
        System.setErr(new java.io.PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.err), true, java.nio.charset.StandardCharsets.UTF_8));
        String fixture = args[0];
        Resources r = new Resources("org://docs/a/b/c");
        StringBuilder acc = new StringBuilder();

        step(acc, r, "d.txt");

        r.resolver("org", Main::table);
        step(acc, r, "d.txt");
        step(acc, r, "../e.txt");
        step(acc, r, "d.txt");

        r.resolver("test", Main::table);
        step(acc, r, "test:denied");
        step(acc, r, "test:gone");
        step(acc, r, "test:boom");
        step(acc, r, "test:denied");

        step(acc, r, "data:,X");
        step(acc, r, "data:;base64,W");

        step(acc, r, "https://example.com/");
        step(acc, r, "http://[bad");

        r.resolver("file", u -> {
            String p = u.startsWith("file://") ? u.substring(7)
                     : u.startsWith("file:") ? u.substring(5) : u;
            try {
                return Outcome.found(java.nio.file.Files.readAllBytes(
                    java.nio.file.Path.of(p)));
            } catch (java.nio.file.NoSuchFileException e) {
                return Outcome.absent();
            } catch (java.io.IOException e) {
                return Outcome.failed(e.getMessage());
            }
        });
        step(acc, r, "file://" + fixture);

        // AND A RESOLVER THAT SAYS NOT YET (rule 8), the one outcome that may be
        // asked again -- so this one defers the FIRST ask and answers the second.
        // Three asks: deferred, found, and found from the cache. If DEFERRED were
        // cached the second would be deferred too and the call count would be one
        // instead of two, so the count is what says the rule holds and not merely
        // that the constant exists.
        final int[] deferOnce = {0};
        r.resolver("defer", u -> {
            deferOnce[0]++;
            if (deferOnce[0] == 1) return Outcome.deferred();
            return Outcome.found("late".getBytes(
                java.nio.charset.StandardCharsets.UTF_8));
        });
        step(acc, r, "defer:x");
        step(acc, r, "defer:x");
        step(acc, r, "defer:x");

        acc.append("calls:").append(r.calls);
        System.out.println(acc.toString());
    }

    static void step(StringBuilder acc, Resources r, String reference) {
        Outcome o = r.get(reference);
        acc.append(o.kind).append(':').append(o.length()).append(' ');
    }
}
