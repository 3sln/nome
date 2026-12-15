#!/bin/bash
# D1673 probes: B25 leftovers (70), a table's min-height.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1673
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}</style>'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
TB='<tr><td style="padding:0;background:blue">X</td></tr>'
TR='<tr><td style="padding:0;background:red">X</td></tr>'
w m1 "<div style=\"height:300px\"><table style=\"min-height:150px;border-spacing:0\">$TR$TB</table></div>"
w m2 "<div style=\"height:300px\"><table style=\"min-height:50%;border-spacing:0\">$TR$TB</table></div>"
w m3 "<table style=\"min-height:150px;height:100px;border-spacing:0\">$TR$TB</table>"
w m4 "<table style=\"min-height:100px;height:150px;border-spacing:0\">$TR$TB</table>"
w m5 "<table style=\"min-height:20px;border-spacing:0\">$TR$TB</table>"
w m6 "<table style=\"min-height:150px;border-spacing:10px\">$TR$TB</table>"
w m7 "<table style=\"min-height:150px;border-spacing:0;padding:10px;border:5px solid black\">$TR$TB</table>"
w m8 "<table style=\"min-height:150px;border-spacing:0;box-sizing:content-box;padding:10px;border:5px solid black\">$TR$TB</table>"
w m9 "<table style=\"min-height:150px;border-spacing:0\"><tr style=\"height:100px\"><td style=\"padding:0;background:red\">X</td></tr>$TB</table>"
w m10 "<div style=\"height:300px\"></div><table style=\"min-height:300px;border-spacing:0\">$TR$TB</table>"
w m11 "<table style=\"min-height:150px;border-spacing:0\"><caption style=\"background:lime\">X</caption>$TR$TB</table>"
w m12 "<div style=\"display:table;min-height:150px\"><div style=\"display:table-row\"><div style=\"display:table-cell;background:red\">X</div></div><div style=\"display:table-row\"><div style=\"display:table-cell;background:blue\">X</div></div></div>"
w m13 "<table style=\"min-height:150px;max-height:100px;border-spacing:0\">$TR$TB</table>"
w m14 "<table style=\"min-height:150px;border-spacing:0\"><tr style=\"height:50%\"><td style=\"padding:0;background:red\">X</td></tr>$TB</table>"
w m15 "<div>X</div><span style=\"display:inline-table;min-height:150px;border-spacing:0;vertical-align:top\">$TR$TB</span>"
w m16 "<table style=\"min-height:150px;border-spacing:0\"><tr><td style=\"padding:0;background:red\"><div style=\"height:50%;width:10px;background:lime\">X</div></td></tr>$TB</table>"
w m17 "<div style=\"display:flex\"><table style=\"min-height:150px;border-spacing:0\">$TR$TB</table></div>"
w m19 "<table style=\"min-height:300px;border-spacing:0\"><tr style=\"height:20%\"><td style=\"padding:0;background:red\">X</td></tr>$TB</table>"
w m20 "<table style=\"height:150px;max-height:100px;border-spacing:0\">$TR$TB</table>"
w m21 "<div style=\"height:100px\"></div><table style=\"min-height:500px;border-spacing:0\">$TR$TB</table>"
w m22 "<table style=\"min-height:150px;border-spacing:0\"><thead><tr><td style=\"padding:0;background:lime\">X</td></tr></thead>$TR$TB</table>"
w m18 "<table style=\"min-height:150px;height:auto;border-spacing:0\"><tr><td style=\"padding:0;background:red;height:30px\">X</td></tr>$TB</table>"
