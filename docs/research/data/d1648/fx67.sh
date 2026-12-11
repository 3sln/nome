#!/bin/bash
# D1648 fixtures: B25 leftovers (67), a sized table's extra height over its rows (engine.go's orth shell: 20px Ahem, transparent text, 400px page).
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1648
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}span{display:inline-block}</style>'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
TD='<tr><td style="padding:0">X</td></tr>'
TB='<tr><td style="padding:0;background:blue">X</td></tr>'
TL='<tr><td style="padding:0;background:lime">X</td></tr>'
TBS='<tr><td style="padding:0;height:200px;background:red">X</td></tr>'
w r65d "<div style=\"height:300px\"></div><table style=\"height:300px;border-spacing:0\"><tr><td style=\"padding:0;height:200px\">X</td></tr>$TB</table>"
w a1 "<table style=\"height:300px;border-spacing:0\">$TBS$TB</table>"
w a2 "<table style=\"height:300px;border-spacing:0\">$TBS$TB$TL</table>"
w a3 "<table style=\"height:300px;border-spacing:0\"><tr style=\"height:100px\"><td style=\"padding:0;background:red\">X</td></tr><tr style=\"height:50px\"><td style=\"padding:0;background:blue\">X</td></tr></table>"
w a4 "<table style=\"height:300px;border-spacing:0\"><tr style=\"height:100px\"><td style=\"padding:0;background:red\">X</td></tr>$TB</table>"
w a5 "<table style=\"height:300px;border-spacing:0\"><tr><td style=\"padding:0;height:100px;background:red\">X</td><td style=\"padding:0;background:lime\">X</td></tr>$TB</table>"
w a6 "<table style=\"height:300px;border-spacing:0\"><tr style=\"height:20%\"><td style=\"padding:0;background:red\">X</td></tr>$TB</table>"
w a7 "<table style=\"height:300px;border-spacing:0\"><thead>$TL</thead><tr style=\"height:100px\"><td style=\"padding:0;background:red\">X</td></tr>$TB</table>"
w a8 "<table style=\"height:300px;border-spacing:0\"><tbody style=\"height:100px\">$TL</tbody><tbody>$TB</tbody></table>"
w a9 "<div style=\"height:300px\"></div><table style=\"height:300px;border-spacing:0\">$TBS$TB$TL</table>"
w a10 "<table style=\"height:300px;border-spacing:0\"><tr><td rowspan=2 style=\"padding:0;background:lime;width:20px\">X</td><td style=\"padding:0;height:100px;background:red\">X</td></tr>$TB</table>"
w a11 "<table style=\"height:300px;border-spacing:0\"><tr><td style=\"padding:0;height:20px;background:red\">X</td></tr><tr><td style=\"padding:0;height:20px;background:blue\">X</td></tr></table>"
w a12 "<table style=\"height:300px;border-spacing:0\"><tr><td style=\"padding:0;height:5px;background:red\">X</td></tr>$TB</table>"
