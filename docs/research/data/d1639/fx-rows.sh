#!/bin/bash
# D1639/D1640 engine-row fixtures, exactly as engine.go's `orth` renders them (span inline-block, 20px Ahem, transparent text, 400px page).
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1639
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}span{display:inline-block}</style>'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
TD='<tr><td style="padding:0">X</td></tr>'
TB='<tr><td style="padding:0;background:blue">X</td></tr>'
# (65) a sized table broken inside a row: its later rows keep their shares
w r65a "<div style=\"height:300px\"></div><table style=\"height:300px;border-spacing:0\">$TD$TB</table>"
w r65b "<div style=\"height:300px\"></div><table style=\"height:300px;border-spacing:0\">$TD$TD$TB</table>"
w r65c "<div style=\"columns:2;column-fill:auto;height:390px\"><div style=\"height:300px\"></div><table style=\"height:145px;border-spacing:0\">$TB</table></div>"
w r65d "<div style=\"height:300px\"></div><table style=\"height:300px;border-spacing:0\"><tr><td style=\"padding:0;height:200px\">X</td></tr>$TB</table>"
# (66) the header and footer rows keep their content's height
w r66a "<div style=\"height:300px\"></div><table style=\"height:145px;border-spacing:0\"><thead>$TB</thead>$TD</table>"
w r66b "<table style=\"height:145px;border-spacing:0\">$TD<tfoot>$TB</tfoot></table>"
w r66c "<table style=\"height:145px;border-spacing:0\"><thead>$TB</thead></table>"
w r66d "<table style=\"height:145px;border-spacing:0\"><thead>$TD</thead>$TB$TB</table>"
# (8) an auto box past its spent maximum: a parallel flow
BL='<div style="height:10px;background:blue"></div>'
w r8f "<div style=\"height:350px\"></div><div style=\"max-height:30px\"><div style=\"height:100px;background:blue\"></div></div>"
w r8g "<div style=\"height:350px\"></div><div style=\"max-height:520px\"><div style=\"height:800px\"></div></div>$BL"
w r8h "<div style=\"height:350px\"></div><div style=\"max-height:520px\"><div style=\"height:450px\"></div><div style=\"height:450px\"></div></div>$BL"
w r8i "<div style=\"height:350px\"></div><div style=\"max-height:30px\"><div style=\"height:100px\"></div></div>$BL"
w r8j "<div style=\"height:350px\"></div><div style=\"max-height:520px;padding-top:10px\"><div style=\"height:800px\"></div></div>$BL"
w r8k "<div style=\"height:350px\"></div><div style=\"max-height:520px;min-height:10px\"><div style=\"height:800px\"></div></div>$BL"
# (4) a flex column in a multicol column
MC='<div style="columns:2;column-gap:0;column-fill:auto;height:300px">'
B20='<div style="height:20px"></div>'
w r4a "$MC<div style=\"display:flex;flex-direction:column\">$B20<div style=\"break-before:column;height:20px;background:blue\"></div></div></div>"
w r4b "$MC<div style=\"display:flex;flex-direction:column\"><div>$B20<div style=\"break-before:column;height:20px;background:blue\"></div></div></div></div>"
I5='<div style="height:100px"></div><div style="height:100px"></div><div style="height:100px"></div><div style="height:100px;background:blue"></div><div style="height:100px"></div>'
w r4c "$MC<div style=\"display:flex;flex-direction:column\">$I5</div></div>"
w r4d "$MC<div style=\"display:flex;flex-direction:column\">$B20<div style=\"break-before:page;height:20px;background:blue\"></div></div></div>"
w r4e "<div style=\"columns:2;column-gap:0\"><div style=\"height:20px\"></div><table style=\"column-span:all;border-spacing:0;width:400px;height:10px;background:blue\"><tr><td style=\"padding:0\"></td></tr></table><div style=\"height:20px\"></div></div>"
w r4f "<div style=\"columns:2;column-gap:0;width:400px\"><div style=\"height:40px\"></div><table style=\"border-spacing:0;width:200px\"><tr><td style=\"height:20px;background:blue;padding:0\"></td></tr></table><div style=\"height:40px\"></div></div>"
w r4g "<div style=\"columns:2;column-gap:0\"><div style=\"display:flex;flex-direction:column\">$I5</div></div>"
# (8): the box itself ends at its maximum (its background), nothing of it past (mutant m7's fixtures)
w r8l "<div style=\"height:350px\"></div><div style=\"max-height:30px;background:blue\"><div style=\"height:100px\"></div></div>"
w r8m "<div style=\"height:350px\"></div><div style=\"max-height:520px;background:blue\"><div style=\"height:450px\"></div><div style=\"height:450px\"></div></div>"
