using System.IO;
using Nome;

var engine = new Engine(Engine.NewConfig());
var medium = new Medium(794 * 64, 1123 * 64, 1123 * 64, 0, 0);
var pdf = engine.Render(File.ReadAllText("invoice.html"), medium);
File.WriteAllBytes("out.pdf", pdf);
