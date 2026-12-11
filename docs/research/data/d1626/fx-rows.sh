#!/bin/bash
# D1626/D1627 engine-row fixtures, exactly as engine.go's `orth` renders them (span inline-block, 20px Ahem, transparent text, 400px page).
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1626
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}span{display:inline-block}</style>'
BL='<span style="width:10px;height:10px;background:blue"></span>'
AX='<b style="position:absolute">'"$BL"'</b>'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
# (61) a table's own break-* is its wrapper's
TS='border-spacing:0'
CAP='<caption style="background:blue;height:20px">X</caption>'
BCAP='<caption style="caption-side:bottom;background:blue;height:20px">X</caption>'
ROW='<tr><td style="padding:0;height:40px;width:100px">X</td></tr>'
PP='<div style="height:30px"></div>'
w r61a "$PP<table style=\"break-before:page;$TS\">$CAP$ROW</table>"
w r61b "<table style=\"break-after:page;$TS\">$ROW$BCAP</table>$PP"
w r61c "<div style=\"height:350px\"></div><table style=\"break-inside:avoid;$TS\">$CAP$ROW</table>"
w r61d "<div style=\"columns:2;height:300px;column-fill:auto\">$PP<table style=\"break-before:column;$TS\">$CAP$ROW</table></div>"
w r61e "<style>@page x{margin:0}</style>$PP<table style=\"page:x;$TS\">$CAP$ROW</table>"
w r61f "$PP<table style=\"break-before:page;$TS\">$ROW$BCAP</table>"
# (62) an abspos box whose paragraph starts on a later page than its containing block
w r62a "<div style=\"height:380px\"></div><div style=\"width:60px\">XXX XX$AX</div>"
w r62b "<div style=\"height:400px\"></div><div style=\"width:60px\">XX$AX</div>"
w r62c "<div style=\"height:370px\"></div><div style=\"width:60px;padding-top:5px\">XXX XX$AX</div>"
w r62d "<div style=\"position:relative\"><div style=\"height:380px\"></div><div style=\"width:60px\">XXX XX$AX</div></div>"
w r62e "<div style=\"height:400px\"></div><div style=\"width:60px\"><div style=\"height:20px\"></div><div style=\"position:absolute;width:10px;height:10px;background:blue\"></div></div>"
w r62f "<div style=\"height:400px\"></div><div style=\"width:60px;padding-top:7px\"><div style=\"position:absolute;width:10px;height:10px;background:blue\"></div></div>"
w r62g "<div style=\"height:380px\"></div><div style=\"width:60px;position:relative\">XXX XX$AX</div>"
# (60) a display:table flex item is stretched
G='<div style="width:50px;height:150px"></div>'
TB='<div style="display:table;background:blue"><div>X</div></div>'
w r60a "<div style=\"display:flex\">$G$TB</div>"
w r60b "<div style=\"display:flex;height:150px\"><div style=\"width:50px\"></div>$TB</div>"
w r60c "<div style=\"display:flex\">$G<div style=\"display:table;background:blue\"><div style=\"display:table-caption\">X</div><div>X</div></div></div>"
w r60d "<div style=\"display:flex\">$G<div style=\"display:table;max-height:60px;background:blue\"><div>X</div></div></div>"
w r60e "<div style=\"display:flex\">$G<div style=\"display:table;margin-top:10px\"><div style=\"display:table-row\"><div style=\"display:table-cell\">X</div></div><div style=\"display:table-row\"><div style=\"display:table-cell;background:blue\">X</div></div></div></div>"
w r60f "<div style=\"display:flex;align-items:flex-start\">$G$TB</div>"
w r60g "<div style=\"display:flex\">$G<div style=\"display:table;align-self:center;background:blue\"><div>X</div></div></div>"
