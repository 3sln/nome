import com._3sln.nome.Engine;
import com._3sln.nome.Frame;
import com._3sln.nome.Generator;
import com._3sln.nome.Medium;

import java.io.BufferedReader;
import java.io.EOFException;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;

class Consumer {
    static final class Ledger implements Generator {
        private final BufferedReader rows;

        Ledger() throws IOException {
            rows = Files.newBufferedReader(Path.of("ledger.tsv"));
            try {
                if (rows.readLine() == null) throw new EOFException("missing ledger header");
            } catch (IOException error) {
                rows.close();
                throw error;
            }
        }

        public String next(int want) throws IOException {
            var chunk = new StringBuilder();
            for (int i = 0; i < Math.max(want, 1); i++) {
                String line = rows.readLine();
                if (line == null) break;
                chunk.append("<tr>");
                for (String field : line.split("\\t", -1)) {
                    chunk.append("<td>").append(field.replace("&", "&amp;")
                        .replace("<", "&lt;").replace(">", "&gt;")).append("</td>");
                }
                chunk.append("</tr>\n");
            }
            return chunk.isEmpty() ? null : chunk.toString();
        }

        public void close() throws IOException {
            rows.close();
        }
    }

    public static void main(String[] args) throws Exception {
        String[] frame = Files.readString(Path.of("frame.html")).split("<!--rows-->", 2);
        var config = Engine.newConfig().generator("x-ledger", ctx -> new Frame(frame[0], frame[1], new Ledger()));
        var medium = new Medium(794 * 64, 1123 * 64, 1123 * 64, 0, 0);
        var pdf = new Engine(config).render(Files.readString(Path.of("index.html")), medium);
        Files.write(Path.of("out.pdf"), pdf);
    }
}
