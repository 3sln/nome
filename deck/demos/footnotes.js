// Footnotes: float: footnote moves a note to the foot of the page that calls it, numbered, with a rule above the footnote area.
import { tryIt } from './lib/try.js';

export default tryIt({ source: `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>Footnotes</title>
<style>
@page { size: A6; margin: 14mm 12mm; @footnote { border-top: 0.5pt solid #99a; padding-top: 3pt; } }
html { font: 9.5pt/1.45 serif; }
body { margin: 0; }
.fn { float: footnote; font-size: 7.5pt; line-height: 1.3; }
.fn::footnote-call { content: counter(footnote); vertical-align: super; font-size: 6pt; }
.fn::footnote-marker { content: counter(footnote) ". "; }
</style>
</head>
<body>
<h1 style="font: bold 13pt sans-serif">Footnotes</h1>
<p>A footnote is written where it is called<span class="fn">This note was written in the middle of the sentence.</span>, and nome moves it to the
foot of the page, numbers it, and leaves a call in the text.</p>
<p>A second note<span class="fn">Notes are numbered in document order.</span> takes the next number. If the notes do not fit, the text gives way
to them, and a note too long for the page continues on the next one.</p>
</body>
</html>
` });
