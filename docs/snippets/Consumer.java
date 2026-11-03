import java.nio.file.Files;
import java.nio.file.Path;

class Consumer {
    public static void main(String[] args) throws Exception {
        var engine = new nome.Engine(nome.Engine.newConfig());
        var medium = new nome.Medium(794 * 64, 1123 * 64, 1123 * 64, 0, 0);
        var pdf = engine.render(Files.readString(Path.of("invoice.html")), medium);
        Files.write(Path.of("out.pdf"), pdf);
    }
}
