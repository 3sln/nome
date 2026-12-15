#!/bin/bash
# D1686 probes: B25 leftovers (71) and (72).
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1686
P='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 200px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}</style>'
MC='<div style="columns:2;column-gap:0;column-fill:auto;height:150px">'
SP='<div style="height:140px"></div>'
w(){ printf '%s%s\n' "$P" "$2" > $S/fx/$1.html; }
X5='X<br>X<br>X<br>X<br>X'
X12='X<br>X<br>X<br>X<br>X<br>X<br>X<br>X<br>X<br>X<br>X<br>X'
# (72) pushed row items
w w4 "<div style=\"height:50px\"></div><div style=\"display:grid;grid-template-columns:100px 100px\"><div style=\"height:300px;background:blue\"></div><div style=\"margin-top:160px;height:20px;background:lime\"></div></div>"
w w5 "<div style=\"height:50px\"></div><div style=\"display:flex;align-items:flex-start\"><div style=\"width:100px;height:500px;background:blue\"></div><div style=\"width:100px;margin-top:360px;height:20px;background:lime\"></div></div>"
w w6 "<div style=\"height:50px\"></div><div style=\"display:flex;align-items:flex-start\"><div style=\"width:100px;height:300px;background:blue\"></div><div style=\"width:100px;margin-top:160px;height:20px;background:lime\"></div><div style=\"width:100px;margin-top:100px;height:20px;background:yellow\"></div></div>"
w w7 "<div style=\"height:50px\"></div><div style=\"display:flex;align-items:flex-end;height:300px\"><div style=\"width:100px;height:300px;background:blue\"></div><div style=\"width:100px;height:20px;background:lime\"></div></div>"
w w8 "<div style=\"height:50px\"></div><div style=\"display:flex;align-items:flex-start\"><div style=\"width:100px;height:300px;background:blue\"></div><div style=\"width:100px;margin-top:160px;height:60px;background:lime\">X<br>X<br>X</div></div>"
w w9 "<div style=\"height:50px\"></div><div style=\"display:flex;align-items:flex-start;padding-top:10px;background:yellow\"><div style=\"width:100px;height:300px;background:blue\"></div><div style=\"width:100px;margin-top:160px;height:20px;background:lime\"></div></div>"
# (71) sized items broken inside their content
w v22 "$SP<div style=\"display:grid\"><div style=\"height:300px;background:lime\">$X12</div></div>"
w v23 "$SP<div style=\"display:grid\"><div style=\"height:200px;background:lime\">$X5</div><div style=\"height:20px;background:blue\"></div></div>"
w v24 "$SP<div style=\"display:grid;grid-template-columns:200px 200px\"><div style=\"height:200px;background:lime\">$X5</div><div style=\"height:100px;background:blue\"></div></div>"
w v25 "$SP<div style=\"display:flex\"><div style=\"width:100px;height:200px;background:lime\"><div>$X5</div></div></div>"
w v26 "$SP<div style=\"display:grid\"><div style=\"height:200px;background:lime;border-bottom:10px solid blue\">$X5</div></div>"
w v27 "$SP<div style=\"display:flex\"><div style=\"width:100px;height:200px;background:lime\">$X5</div><div style=\"width:100px;height:20px;background:blue\"></div></div>"
w v28 "$SP<div style=\"display:grid\"><div style=\"height:200px;background:lime\"><div style=\"height:100px;background:blue\"></div></div></div>"
w v29 "$SP<div style=\"display:flex;flex-direction:column\"><div style=\"height:200px;background:lime\">$X5</div></div>"
w v30 "$MC<div style=\"display:grid\"><div style=\"height:100px\"></div><div style=\"height:200px;background:lime\">$X5</div></div></div>"
w v31 "$SP<div style=\"height:300px;background:lime\">$X12</div>"
w v32 "$SP<div style=\"display:flex\"><div style=\"width:100px;height:300px;background:lime\">$X12</div></div>"
