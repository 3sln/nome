using System;
using System.IO;
using System.Net;
using System.Text;
using Nome;

var frame = File.ReadAllText("frame.html").Split("<!--rows-->", 2);
var config = Engine.NewConfig().Generator("x-ledger", ctx => new Frame(frame[0], frame[1], new Ledger()));
var medium = new Medium(794 * 64, 1123 * 64, 1123 * 64, 0, 0);
var pdf = new Engine(config).Render(File.ReadAllText("index.html"), medium);
File.WriteAllBytes("out.pdf", pdf);

sealed class Ledger : IGenerator
{
    readonly StreamReader rows;

    public Ledger()
    {
        rows = File.OpenText("ledger.tsv");
        try
        {
            if (rows.ReadLine() is null) throw new EndOfStreamException("missing ledger header");
        }
        catch
        {
            rows.Dispose();
            throw;
        }
    }

    public string Next(int want)
    {
        var chunk = new StringBuilder();
        for (int i = 0; i < Math.Max(want, 1); i++)
        {
            var line = rows.ReadLine();
            if (line is null) break;
            chunk.Append("<tr>");
            foreach (var field in line.Split('\t'))
                chunk.Append("<td>").Append(WebUtility.HtmlEncode(field)).Append("</td>");
            chunk.Append("</tr>\n");
        }
        return chunk.Length == 0 ? null! : chunk.ToString();
    }

    public void Dispose() => rows.Dispose();
}
