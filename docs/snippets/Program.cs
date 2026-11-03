using System.IO;

var engine = new nome.Engine(nome.Engine.NewConfig());
var medium = new nome.Medium(794 * 64, 1123 * 64, 1123 * 64, 0, 0);
var pdf = engine.Render(File.ReadAllText("invoice.html"), medium);
File.WriteAllBytes("out.pdf", pdf);
