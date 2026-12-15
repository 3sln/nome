#!/bin/bash
# D1696 probes: B25 leftovers (73) and (4)'s balanced form.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1696
P='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 200px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}</style>'
MC='<div style="columns:2;column-gap:0;column-fill:auto;height:150px">'
BC='<div style="columns:2;column-gap:0">'
w(){ printf '%s%s\n' "$P" "$2" > $S/fx/$1.html; }
X5='X<br>X<br>X<br>X<br>X'
X12='X<br>X<br>X<br>X<br>X<br>X<br>X<br>X<br>X<br>X<br>X<br>X'
I5='<div style="height:50px;background:blue"></div><div style="height:50px;background:lime"></div><div style="height:50px;background:red"></div><div style="height:50px;background:yellow"></div><div style="height:50px;background:orange"></div>'
# (73) a sized item broken inside its lines at a column's foot
w a1 "$MC<div style=\"display:grid\"><div style=\"height:100px\"></div><div style=\"height:200px;background:lime\">$X5</div></div></div>"
w a2 "$MC<div style=\"display:grid\"><div style=\"height:90px\"></div><div style=\"height:200px;background:lime\">$X5</div></div></div>"
w a3 "$MC<div style=\"display:flex\"><div style=\"width:100px;margin-top:100px;height:200px;background:lime\">$X5</div></div></div>"
w a4 "$MC<div style=\"height:100px\"></div><div style=\"display:grid\"><div style=\"height:200px;background:lime\">$X5</div></div></div>"
w a5 "$MC<div style=\"height:100px\"></div><div style=\"display:flex\"><div style=\"width:100px;height:200px;background:lime\">$X5</div></div></div>"
w a6 "$MC<div style=\"height:100px\"></div><div style=\"display:grid;grid-template-columns:100px 100px\"><div style=\"height:200px;background:lime\">$X5</div><div style=\"height:120px;background:blue\">$X5</div></div></div>"
w a7 "$MC<div style=\"height:100px\"></div><div style=\"display:flex;flex-direction:column\"><div style=\"height:200px;background:lime\">$X5</div></div></div>"
w a8 "$MC<div style=\"height:100px\"></div><table style=\"border-spacing:0\"><tr><td style=\"padding:0;width:100px;height:200px;background:lime\">$X5</td></tr></table></div>"
w a9 "<div style=\"height:100px\"></div><div style=\"display:grid\"><div style=\"height:200px;background:lime\">$X5</div></div>"
# (4)'s balanced form
w b1 "$BC<div style=\"display:flex;flex-direction:column\">$I5</div></div>"
w b2 "$BC$I5</div>"
w b3 "$BC<div style=\"display:flex\"><div style=\"width:100px;height:250px;background:lime\"></div></div></div>"
w b4 "$BC<div style=\"display:grid\">$I5</div></div>"
w b5 "$BC<div style=\"display:flex;flex-direction:column\"><div style=\"height:250px;background:lime\"></div></div></div>"
w b6 "$BC<div style=\"display:flex;flex-direction:column\">$I5</div><div style=\"height:50px;background:black\"></div></div>"
w b7 "$BC<div style=\"display:flex;flex-direction:column\"><div style=\"background:lime\">$X12</div></div></div>"
w b8 "$BC<table style=\"border-spacing:0;width:200px\"><tr><td style=\"padding:0;height:250px;background:lime\"></td></tr></table></div>"
w a10 "<div style=\"height:150px\"></div><div style=\"display:grid\"><div style=\"height:200px;background:lime\">$X5</div></div>"
w a11 "<div style=\"height:150px\"></div><div style=\"display:flex\"><div style=\"width:100px;height:200px;background:lime\">$X5</div></div>"
w a12 "<div style=\"height:150px\"></div><div style=\"height:200px;background:lime\">$X5</div>"
w a13 "<div style=\"height:150px\"></div><div style=\"height:200px;background:lime\"><div>$X5</div></div>"
w a14 "<div style=\"height:150px\"></div><div style=\"display:grid\"><div style=\"height:200px;background:lime\"><div>$X5</div></div></div>"
w a15 "<div style=\"display:flex\"><div style=\"width:100px;margin-top:150px;height:200px;background:lime\">$X5</div></div>"
w a16 "<div style=\"display:flex\"><div style=\"width:100px;margin-top:150px;height:200px;background:lime\"></div></div>"
w a17 "$MC<div style=\"display:flex\"><div style=\"width:100px;margin-top:100px;height:200px;background:lime\"></div></div></div>"
w a18 "<div style=\"display:grid\"><div style=\"margin-top:150px;height:200px;background:lime\">$X5</div></div>"
w a19 "$MC<div style=\"display:grid\"><div style=\"margin-top:100px;height:200px;background:lime\">$X5</div></div></div>"
w a20 "<div style=\"display:flex\"><div style=\"width:100px;padding-top:150px;height:200px;background:lime\">$X5</div></div>"
w a21 "<div style=\"display:grid\"><div style=\"margin-top:150px;height:200px;background:lime\"></div></div>"
w a22 "<div style=\"display:flex;flex-direction:column\"><div style=\"margin-top:150px;height:200px;background:lime\">$X5</div></div>"
w a23 "<div style=\"display:flex;flex-wrap:wrap\"><div style=\"width:100px;margin-top:150px;height:200px;background:lime\">$X5</div><div style=\"width:100%;height:20px;background:blue\"></div></div>"
w a24 "<div style=\"display:flex;align-items:flex-start\"><div style=\"width:100px;margin-top:150px;height:200px;background:lime\">$X5</div><div style=\"width:100px;height:300px;background:blue\">$X12</div></div>"
w a25 "<div style=\"display:flex\"><div style=\"width:100px;margin-top:100px;height:450px;background:lime\">$X5</div></div><div style=\"height:20px;background:blue\"></div>"
w a26 "<div style=\"display:flex\"><div style=\"width:100px;margin-top:150px;margin-bottom:30px;height:200px;background:lime\">$X5</div></div><div style=\"height:20px;background:blue\"></div>"
w a27 "<div style=\"display:grid;grid-template-columns:100px 100px\"><div style=\"margin-top:150px;height:200px;background:lime\">$X5</div><div style=\"height:300px;background:blue\"></div></div>"
w a28 "<div style=\"display:flex\"><div style=\"width:100px;margin-top:150px;background:lime\">$X5</div></div>"
w a29 "<div style=\"display:flex\"><div style=\"width:100px;margin-top:150px;background:lime\"><div style=\"height:200px\"></div></div></div>"
w a30 "<div style=\"display:flex;align-items:center;height:400px\"><div style=\"width:100px;height:200px;background:lime\">$X5</div></div>"
w a32 "<div style=\"display:flex;flex-direction:column\"><div style=\"margin-top:150px;height:200px;background:lime\"></div><div style=\"height:20px;background:blue\"></div></div>"
w a33 "<div style=\"display:flex;flex-direction:column\"><div style=\"margin-top:150px;height:200px;background:lime\">$X5</div><div style=\"height:20px;background:blue\"></div></div>"
w a34 "$MC<div style=\"display:flex;flex-direction:column\"><div style=\"margin-top:100px;height:200px;background:lime\">$X5</div></div></div>"
w a35 "<div style=\"display:flex;flex-direction:column;height:400px\"><div style=\"margin-top:150px;height:200px;background:lime\">$X5</div><div style=\"height:20px;background:blue\"></div></div>"
w a31 "$MC<div style=\"display:grid\"><div style=\"margin-top:100px;height:200px;background:lime\"></div></div></div>"
w a36 "<div style=\"margin-top:150px;margin-bottom:30px;height:200px;background:lime\">$X5</div><div style=\"height:20px;background:blue\"></div>"
w a37 "<div style=\"display:flex;flex-direction:column\"><div style=\"margin-top:150px;margin-bottom:30px;height:200px;background:lime\">$X5</div></div><div style=\"height:20px;background:blue\"></div>"
w a38 "<div style=\"display:grid\"><div style=\"margin-top:150px;margin-bottom:30px;height:200px;background:lime\">$X5</div></div><div style=\"height:20px;background:blue\"></div>"
w a39 "<div style=\"display:flex\"><div style=\"width:100px;margin-top:150px;margin-bottom:30px;height:200px;background:lime\"></div></div><div style=\"height:20px;background:blue\"></div>"
