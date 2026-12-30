// Margin boxes: a running head from the document (string-set), page X of Y, and a different first page.
import { tryIt } from './lib/try.js';

export default tryIt({ source: `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>Margin boxes</title>
<style>
@page {
  size: A6;
  margin: 16mm 12mm;
  @top-left { content: string(section); font: italic 8pt serif; color: #556; }
  @top-right { content: "Margin boxes"; font: 8pt sans-serif; color: #556; }
  @bottom-center { content: "Page " counter(page) " of " counter(pages); font: 8pt sans-serif; }
}
@page :first { @top-left { content: none; } }
html { font: 9.5pt/1.4 serif; }
body { margin: 0; }
h2 { font: bold 12pt sans-serif; string-set: section content(); break-before: page; }
h2:first-child { break-before: auto; }
</style>
</head>
<body>
<h2>The first section</h2>
<p>Each page's top-left margin box shows the section the page is in: the heading sets a named string, and the margin box reads it.</p>
<p>The bottom margin box counts the pages, and the first page has no running head.</p>
<h2>The second section</h2>
<p>A new section starts a new page, and its running head changes with it.</p>
<h2>The third section</h2>
<p>Change the page size, the margins or the content of a margin box and render again.</p>
</body>
</html>
` });
