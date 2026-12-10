import com._3sln.nome.Engine;
import com._3sln.nome.Medium;
import java.nio.file.Files;
import java.nio.file.Path;

class Consumer {
    public static void main(String[] args) throws Exception {
        var engine = new Engine(Engine.newConfig());
        var medium = new Medium(794 * 64, 1123 * 64, 1123 * 64, 0, 0);
        var pdf = engine.render(Files.readString(Path.of("invoice.html")), medium);
        Files.write(Path.of("out.pdf"), pdf);
    }
}
