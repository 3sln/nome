#!/bin/bash
# D1631/D1632 engine-row fixtures, exactly as engine.go's `orth` renders them (span inline-block, 20px Ahem, transparent text, 400px page).
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1631
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}span{display:inline-block}</style>'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
# (63) a box with no break point of its own before an avoided break
AV='<div style="height:40px;break-inside:avoid"></div>'
w r63a "<div style=\"height:360px\"></div><p style=\"margin:0;height:30px;break-after:avoid;background:blue\"></p>$AV"
w r63b "<div style=\"height:360px\"></div><p style=\"margin:0;height:30px;break-after:avoid;background:blue\"></p><div>X</div>"
w r63c "<div style=\"height:360px\"></div><div style=\"height:30px;break-after:avoid;background:blue\"><div style=\"height:10px\"></div><div style=\"height:10px\"></div></div>$AV"
w r63d "<div style=\"height:360px\"></div><div style=\"break-after:avoid\"><div style=\"height:20px;background:blue\"></div></div>$AV"
w r63e "<div style=\"height:360px\"></div><p style=\"margin:0;height:30px;break-after:avoid;background:blue\"><span style=\"position:absolute\"></span></p>$AV"
w r63f "<div style=\"height:300px\"></div><p style=\"margin:0;height:90px;break-after:avoid;background:blue\">X<br>X<br>X<br>X</p>$AV"
w r63g "<div style=\"height:300px\"></div><p style=\"margin:0;break-after:avoid;background:blue\">X<br>X<br>X<br>X</p>$AV"
w r63i "<div style=\"height:360px\"></div><div style=\"break-after:avoid\"><div style=\"height:20px\"></div><div style=\"height:20px;background:blue\"></div></div>$AV"
w r63h "<div style=\"height:360px\"></div><p style=\"margin:0;height:30px;break-after:avoid;background:blue\"></p><div style=\"height:40px\"></div>"
# (64) a table with a height of its own crossing the page
TD='<tr><td style="padding:0">X</td></tr>'
w r64a "<div style=\"height:300px\"></div><table style=\"height:145px;border-spacing:0;background:blue\">$TD</table>"
w r64b "<div style=\"height:300px\"></div><table style=\"height:900px;border-spacing:0;background:blue\">$TD</table>"
w r64c "<div style=\"height:300px\"></div><div style=\"display:flex\"><div style=\"width:50px;height:150px\"></div><div style=\"display:table;height:145px;background:blue\"><div>X</div></div></div>"
w r64d "<div style=\"height:300px\"></div><div style=\"display:flex\"><div style=\"width:50px;height:150px\"></div><div style=\"display:table;background:blue\"><div>X</div></div></div>"
w r64e "<div style=\"height:300px\"></div><table style=\"height:145px;border-spacing:0;background:blue\"><caption style=\"height:20px\">C</caption>$TD</table>"
w r64f "<div style=\"height:300px\"></div><table style=\"height:145px;border-spacing:0;background:blue\"><tr style=\"break-inside:avoid\"><td style=\"padding:0\">X</td></tr></table>"
# (60) the inline axis
TB='<div style="display:table;background:blue"><div>X</div></div>'
G='<div style="width:50px;height:150px"></div>'
w r60h "<div style=\"display:flex;flex-direction:column;width:200px\">$G$TB</div>"
w r60i "<div style=\"display:grid;grid-template-columns:50px 300px\">$G$TB</div>"
w r60j "<div style=\"display:flex;flex-direction:column;width:200px\">$G<div style=\"display:table;margin:0 10px;background:blue\"><div>X</div></div></div>"
w r60k "<div style=\"display:flex;flex-direction:column;width:200px\">$G<div style=\"display:table;max-width:120px;background:blue\"><div>X</div></div></div>"
w r60l "<div style=\"display:inline-flex\">$G$TB</div>"
w r60m "<div style=\"display:flex;flex-direction:column;width:200px;align-items:flex-start\">$G$TB</div>"
# (8) a visible box's max-height across a break
MX='<div style="height:100px"></div><div style="height:100px"></div>'
BL='<div style="height:10px;background:blue"></div>'
w r8a "<div style=\"height:350px\"></div><div style=\"max-height:120px\">$MX</div>$BL"
w r8b "<div style=\"height:350px\"></div><div style=\"max-height:120px;padding-top:10px\">$MX</div>$BL"
w r8c "<div style=\"height:350px\"></div><div style=\"max-height:120px;min-height:20px\">$MX</div>$BL"
w r8d "<div style=\"height:350px\"></div><div><div style=\"max-height:120px\">$MX</div></div>$BL"
w r8e "<div style=\"height:350px\"></div><div style=\"max-height:300px\">$MX</div>$BL"
w r60n "<div style=\"display:flex;flex-direction:column;width:200px\">$G<div style=\"display:table;margin-left:auto;background:blue\"><div>X</div></div></div>"
w r63j "<div style=\"height:360px\"></div><div style=\"height:30px;break-after:avoid\"><div style=\"height:10px\"></div><div style=\"height:25px;background:blue\"></div></div>$AV"
w r63k "<div style=\"height:360px\"></div><div style=\"break-after:avoid\"><div style=\"height:30px\"><div style=\"height:10px\"></div><div style=\"height:25px;background:blue\"></div></div></div>$AV"
