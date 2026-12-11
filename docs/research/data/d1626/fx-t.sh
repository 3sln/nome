#!/bin/bash
# D1626 (61) fixtures: a table's own break-* and its captions.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1626
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}table{border-spacing:0}td{padding:0;background:lime;width:100px;height:40px}caption{background:blue;height:20px}p{margin:0;height:30px;background:yellow}</style>'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
CAP='<caption>C</caption>'
BCAP='<caption style="caption-side:bottom">C</caption>'
ROW='<tr><td>X</td></tr>'
w t1 "<p></p><table style=\"break-before:page\">$CAP$ROW</table>"
w t2 "<table style=\"break-after:page\">$ROW$BCAP</table><p></p>"
w t3 "<p></p><table style=\"break-before:page\">$ROW$BCAP</table>"
w t4 "<table style=\"break-after:page\">$CAP$ROW</table><p></p>"
w t5 "<p></p><table style=\"break-before:page\">$CAP$CAP$ROW$BCAP</table><p></p>"
w t6 "<p></p><table style=\"break-before:page;break-after:page\">$CAP$ROW$BCAP</table><p></p>"
w t7 "<div style=\"height:350px\"></div><table style=\"break-inside:avoid\">$CAP$ROW</table>"
w t8 "<div style=\"height:370px\"></div><table style=\"break-inside:avoid\">$CAP$ROW</table>"
w t9 "<div><p></p><table style=\"break-before:page\">$CAP$ROW</table></div>"
w t10 "<p></p><table style=\"break-before:right\">$CAP$ROW</table>"
w t11 "<p></p><table style=\"break-before:avoid\">$CAP$ROW</table>"
w t12 "<div style=\"height:360px\"></div><p style=\"break-after:avoid\"></p><table>$CAP$ROW</table>"
w t13 "<div style=\"height:360px\"></div><p></p><table style=\"break-before:avoid\">$CAP$ROW</table>"
w t14 "<p></p><table style=\"break-before:page\"><caption>C</caption><tbody style=\"break-before:page\">$ROW</tbody></table>"
w t15 "<p></p><table style=\"break-before:page;page:x\">$CAP$ROW</table>"
w t16 "<style>@page x{size:300px 300px}</style><p></p><table style=\"page:x\">$CAP$ROW</table>"
w t17 "<div style=\"columns:2;height:300px;column-fill:auto\"><p></p><table style=\"break-before:column\">$CAP$ROW</table></div>"
w t18 "<div style=\"height:360px\"></div><p style=\"break-after:avoid\"></p><table>$ROW</table>"
w t19 "<div style=\"height:360px\"></div><p></p><table style=\"break-before:avoid\">$ROW</table>"
w t20 "<div style=\"height:350px\"></div><table style=\"break-inside:avoid\">$ROW$BCAP</table>"
w t21 "<div style=\"height:360px\"></div><p style=\"break-after:avoid\"></p><div style=\"height:40px;background:lime\"></div>"
w t22 "<div style=\"height:360px\"></div><p style=\"break-after:avoid\"></p><div style=\"display:flow-root\"><div style=\"height:40px;background:lime\"></div></div>"
w t23 "<div style=\"height:360px\"></div><p style=\"break-after:avoid\"></p><div style=\"height:40px;break-inside:avoid;background:lime\"></div>"
w t24 "<div style=\"height:360px\"></div><p style=\"break-after:avoid\"></p><div style=\"background:lime\">X</div>"
w t25 "<div style=\"height:360px\"></div><h2 style=\"margin:0;height:30px;background:yellow\">H</h2><table><tr><td style=\"padding:0;background:lime;height:40px\">X</td></tr></table>"
w t26 "<div style=\"height:360px\"></div><p style=\"break-after:avoid\"></p><div style=\"display:flex\"><div style=\"height:40px;width:100px;background:lime\">X</div></div>"
w t27 "<div style=\"height:360px\"></div><h2 style=\"break-after:avoid;margin:0;font-size:20px;height:auto;background:yellow\">H</h2><table><tr><td style=\"padding:0;background:lime;height:40px\">X</td></tr></table>"
w t28 "<div style=\"height:360px\"></div><h2 style=\"break-after:avoid;margin:0;font-size:20px;height:auto;background:yellow\">H</h2><div style=\"background:lime\">X</div>"
w t29 "<div style=\"height:340px\"></div><h2 style=\"break-after:avoid;margin:0;font-size:20px;background:yellow\">H<br>H</h2><div style=\"background:lime;height:40px;break-inside:avoid\">X</div>"
