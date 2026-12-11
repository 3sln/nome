#!/bin/bash
# D1662 fixtures: B25 leftovers (69), a row's percentage height against the table's height (20px Ahem, transparent text, 400px page).
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1662
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}</style>'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
TB='<tr><td style="padding:0;background:blue">X</td></tr>'
TL='<tr><td style="padding:0;background:lime">X</td></tr>'
R(){ printf '<tr style="height:%s"><td style="padding:0;background:%s">X</td></tr>' "$1" "$2"; }
w p1 "<table style=\"height:300px;border-spacing:0\">$(R 20% red)$TB</table>"
w p2 "<table style=\"height:300px;border-spacing:0\"><tbody>$(R 20% red)$TB</tbody></table>"
w p3 "<table style=\"height:300px;border-spacing:0\">$(R 20% red)$(R 30% lime)$TB</table>"
w p4 "<table style=\"height:300px;border-spacing:0\"><thead>$(R 20% lime)</thead>$(R 20% red)$TB</table>"
w p5 "<table style=\"border-spacing:0\">$(R 20% red)$TB</table>"
w p6 "<div style=\"height:300px\"><table style=\"height:100%;border-spacing:0\">$(R 20% red)$TB</table></div>"
w p7 "<table style=\"height:300px;border-spacing:10px\">$(R 20% red)$TB</table>"
w p8 "<table style=\"height:300px;border-spacing:0;padding:10px;border:5px solid black\">$(R 20% red)$TB</table>"
w p9 "<table style=\"height:300px;border-spacing:0\">$(R 1% red)$TB</table>"
w p10 "<table style=\"height:300px;border-spacing:0\">$(R 'calc(20% + 10px)' red)$TB</table>"
w p11 "<table style=\"height:300px;border-spacing:0\"><tr style=\"height:20%\"><td style=\"padding:0;background:red;height:100px\">X</td></tr>$TB</table>"
w p12 "<table style=\"height:300px;border-spacing:0\"><tr style=\"height:20%\"><td style=\"padding:0;background:red\"><div style=\"height:50%;background:lime;width:10px\"></div></td></tr>$TB</table>"
w p13 "<table style=\"height:300px;border-spacing:0\">$(R 50% red)$(R 50% lime)$(R 50% blue)</table>"
w p14 "<div style=\"height:300px\"></div><table style=\"height:300px;border-spacing:0\">$(R 20% red)$TB</table>"
w p15 "<table style=\"height:300px;border-spacing:0;box-sizing:content-box\">$(R 20% red)$TB</table>"
w p16 "<table style=\"height:300px;border-spacing:0;writing-mode:vertical-rl\">$(R 20% red)$TB</table>"
w p17 "<div style=\"display:table;height:300px\"><div style=\"display:table-row;height:20%\"><div style=\"display:table-cell;background:red\">X</div></div><div style=\"display:table-row\"><div style=\"display:table-cell;background:blue\">X</div></div></div>"
w p18 "<table style=\"height:300px;border-spacing:0\">$(R 50% red)$(R 50% lime)$TB</table>"
