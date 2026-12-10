#!/bin/bash
# D1605/D1606 engine-row fixtures, exactly as engine.go's `orth` renders them (span inline-block, 20px Ahem, 400px page).
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1605
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}span{display:inline-block}</style>'
BL='<span style="width:10px;height:10px;background:blue"></span>'
AB='<b style="position:absolute"></b>'
FL='<b style="float:left"></b>'
AX='<b style="position:absolute">'"$BL"'</b>'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
w e1 '<div style="width:60px;text-align:right">'"$BL"' '"$AB"'XXX</div>'
w e2 '<div style="width:60px;text-align:center">'"$BL"' '"$AB"'XXX</div>'
w e3 '<div style="width:60px;text-align:right">'"$BL"' '"$FL"'XXX</div>'
w e4 '<div style="width:60px;text-align:right">'"$BL"' '"$AB$AB"'XXX</div>'
w e5 '<div style="width:60px;text-align:right;white-space:pre-wrap">'"$BL"' '"$AB"'XXX</div>'
w e6 '<div style="width:100px;text-align:justify">'"$BL"' '"$BL"' '"$AB"'XXXX</div>'
w e7 '<div style="width:60px;text-align:right">'"$BL"' <span></span>XXX</div>'
w e8 '<div style="width:60px;text-align:right">'"$BL"' '"$AB"' XXX</div>'
w f1 '<div style="width:100px;text-align:right">X'"$AX"'</div>'
w f2 '<div style="width:100px;text-align:center">X'"$AX"'</div>'
w f3 '<div style="width:200px"><b style="float:left;width:50px;height:50px"></b>X'"$AX"'</div>'
w f4 '<div style="width:120px;text-align:justify">X X'"$AX"' XXXX</div>'
w f5 '<div style="width:60px;text-align:right">XX '"$AX"'XX</div>'
w f6 '<div style="width:100px;text-align:right">'"$AX"'X</div>'
w f7 '<div dir=rtl style="width:100px;text-align:center">X'"$AX"'</div>'
w f8 '<div dir=rtl style="width:100px">X'"$AX"'</div>'
w f9 '<div style="width:100px">X'"$AX"'</div>'
w f10 '<div style="width:100px;text-align:right">X<b style="position:absolute;left:0">'"$BL"'</b></div>'
for f in ${@:-e1 e2 e3 e4 e5 e6 e7 e8 f1 f2 f3 f4 f5 f6 f7 f8 f9 f10}; do
  python3 $S/boxes.py $S/fx/$f.html base=$S/base ${CUR:+cur=$CUR}
done
