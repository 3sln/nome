#!/bin/bash
# D1663 probes: a table's percentage height against a definite containing block.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1662
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}</style>'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
TB='<tr><td style="padding:0;background:blue">X</td></tr>'
TR='<tr><td style="padding:0;background:red">X</td></tr>'
w t1 "<div style=\"height:300px\"><table style=\"height:100%;border-spacing:0\">$TR$TB</table></div>"
w t2 "<div style=\"height:300px\"><table style=\"height:50%;border-spacing:0\">$TR$TB</table></div>"
w t3 "<div style=\"height:300px\"><div style=\"display:table;height:50%\"><div style=\"display:table-row\"><div style=\"display:table-cell;background:red\">X</div></div><div style=\"display:table-row\"><div style=\"display:table-cell;background:blue\">X</div></div></div></div>"
w t4 "<table style=\"height:50%;border-spacing:0\">$TR$TB</table>"
w t5 "<div style=\"height:300px\"><table style=\"height:50%;border-spacing:0;margin-top:20px\">$TR$TB</table></div>"
w t6 "<div style=\"height:300px\"><table style=\"height:100%;border-spacing:0\"><caption style=\"background:lime\">X</caption>$TR$TB</table></div>"
w t7 "<div style=\"height:300px\"><table style=\"height:calc(50% + 20px);border-spacing:0\">$TR$TB</table></div>"
w t8 "<div style=\"height:300px\"><table style=\"min-height:50%;border-spacing:0\">$TR$TB</table></div>"
w t9 "<div style=\"height:300px;display:flex\"><table style=\"height:50%;border-spacing:0\">$TR$TB</table></div>"
w t10 "<div style=\"height:300px\"><table style=\"height:100%;border-spacing:0;padding:10px;border:5px solid black\">$TR$TB</table></div>"
w t11 "<div style=\"height:300px\"><table style=\"height:50%;border-spacing:0\"><tr><td style=\"padding:0;background:red\"><div style=\"height:50%;width:10px;background:lime\"></div></td></tr>$TB</table></div>"
w t12 "<div style=\"height:300px\"><table style=\"min-height:150px;border-spacing:0\">$TR$TB</table></div>"
w t13 "<div style=\"height:300px\"><span style=\"display:inline-table;height:50%;border-spacing:0\">$TR$TB</span></div>"
w t14 "<div style=\"height:300px\"><table style=\"height:50%;border-spacing:0\"><caption style=\"height:50%;background:lime\">X</caption>$TR$TB</table></div>"
w t15 "<div style=\"height:200px\"></div><div style=\"height:300px\"><table style=\"height:100%;border-spacing:0\">$TR$TB</table></div>"
