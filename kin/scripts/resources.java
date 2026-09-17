// The JVM arm of the resource-registry scenario. See `kin/scripts/resources`.
import nome.Resources;
import nome.Resources.Outcome;

public class Main {
    static Outcome table(String url) {
        if (url.equals("org://docs/a/b/d.txt")) return Outcome.found("delta".getBytes());
        if (url.equals("org://docs/a/e.txt")) return Outcome.found("eps".getBytes());
        if (url.equals("test:denied")) return Outcome.denied("policy");
        if (url.equals("test:gone")) return Outcome.absent();
        if (url.equals("test:boom")) return Outcome.failed("boom");
        return Outcome.absent();
    }

    public static void main(String[] args) throws Exception {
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

        acc.append("calls:").append(r.calls);
        System.out.println(acc.toString());
    }

    static void step(StringBuilder acc, Resources r, String reference) {
        Outcome o = r.get(reference);
        acc.append(o.kind).append(':').append(o.length()).append(' ');
    }
}
