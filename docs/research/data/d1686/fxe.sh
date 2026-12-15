#!/bin/bash
# D1686: the four engine rows the change moved (D1531, D1574, D1591, D1564), for local headless Chrome.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1686
P='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 200px;margin:0}body{margin:0;font:20px/20px Ahem;color:transparent}p{margin:0}.b{background:blue}.r{background:red}.y{background:yellow}.k{background:black}</style>'
w(){ printf '%s%s\n' "$P" "$2" > $S/fx/$1.html; }
w e1 '<div style="height:100px;display:flex;flex-direction:column"><div style="height:50px;flex:none"><div class=b style="height:350px"></div></div><div class=r style="height:200px;flex:none"></div></div><p>x</p>'
w e2 '<div class=r style="height:120px"></div><div style="display:flex;align-items:flex-end"><div class=b style="width:100px">a<br>b<br>c<br>d<br>e<br>f</div><div class=y style="width:100px;height:20px"></div></div>'
w e3 '<div class=r style="height:120px"></div><div style="display:flex;align-items:flex-end"><div class=b style="width:100px;height:20px"></div><div class=y style="width:100px">a<br>b<br>c<br>d<br>e<br>f</div></div>'
w e4 '<div style="height:150px"></div><div style="display:flex;flex-direction:column;height:150px"><div class=r style="height:10px"></div><div class=y style="height:130px"><div class=k style="height:50px"></div><div class=k style="height:50px"></div></div></div>'
