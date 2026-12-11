#!/bin/bash
# D1627 (60) fixtures: a display:table flex (and grid) item stretched.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1626
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}.g{height:150px;width:50px;background:green}.t{display:table;background:yellow;border-bottom:5px solid black}</style>'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
T='<div class="t"><div>X</div></div>'
w s1 "<div style=\"display:flex\"><div class=\"g\"></div>$T</div>"
w s2 "<div style=\"display:flex;height:150px\"><div style=\"width:50px;background:green\"></div>$T</div>"
w s3 "<div style=\"display:flex\"><div class=\"g\"></div><div class=\"t\"><div style=\"display:table-caption;background:blue\">X</div><div>X</div></div></div>"
w s4 "<div style=\"display:flex;align-items:flex-start\"><div class=\"g\"></div>$T</div>"
w s5 "<div style=\"display:flex\"><div class=\"g\"></div><div class=\"t\" style=\"height:50px\"><div>X</div></div></div>"
w s6 "<div style=\"display:flex;flex-direction:column;width:200px\"><div class=\"g\"></div>$T</div>"
w s7 "<div style=\"display:grid;grid-template-columns:50px auto\"><div class=\"g\"></div>$T</div>"
w s8 "<div style=\"display:flex\"><div class=\"g\"></div><div class=\"t\" style=\"margin-top:10px;border-top:3px solid blue\"><div style=\"display:table-row\"><div style=\"display:table-cell;background:lime\">X</div></div><div style=\"display:table-row\"><div style=\"display:table-cell;background:red\">X</div></div></div></div>"
w s9 "<div style=\"display:flex;flex-wrap:wrap;width:120px\"><div class=\"g\"></div>$T<div style=\"width:120px;height:30px;background:blue\"></div></div>"
w s10 "<div style=\"display:flex\"><div class=\"g\"></div><div class=\"t\" style=\"max-height:60px\"><div>X</div></div></div>"
w s11 "<div style=\"display:inline-flex\"><div class=\"g\"></div>$T</div>"
w s12 "<div style=\"display:flex\"><div class=\"g\"></div><div class=\"t\" style=\"border-spacing:0 10px\"><div style=\"display:table-cell;background:lime\">X</div></div></div>"
