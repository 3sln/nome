#!/bin/sh
# D1599 fixtures: Ahem 20px/1 (a space is 20px); blue (B) 10px inline-block, lime (L) text boxes.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1599
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}i{display:inline-block;width:10px;height:10px;background:blue}.b{background:lime}.a{position:absolute}.f{float:left}.r{float:right}</style>'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
w w1 '<div><span class=a></span> <i></i></div>'
w w2 '<div><span style="position:fixed;display:inline-block"></span> <i></i></div>'
w w3 '<div><span class=f></span> <i></i></div>'
w w4 '<div><span class=f></span> <span class=b>X</span></div>'
w w5 '<div style="text-align:right"><span class=b>X</span> <span class=a></span></div>'
w w6 '<div><span class=b>X</span> <span class=a></span> <i></i></div>'
w w7 '<div><span class=f></span> <span class=f></span> <i></i></div>'
w w8 '<div><span class=b>X</span><br> <span class=a></span> <i></i></div>'
w w9 '<div style="text-indent:40px"><span class=f></span> <i></i></div>'
w w10 '<div><span style="display:none"></span> <i></i></div>'
w w11 '<ul style="margin:0;padding:0 0 0 40px"><li><span class=f></span> <i></i></li></ul>'
w w12 '<div><span class=f style="width:20px;height:20px;background:red"></span> <i></i></div>'
w w13 '<div style="width:60px"><span class=b>XX</span> <span class=a></span> <span class=b>XX</span></div>'
w w14 '<div style="white-space:pre-wrap"><span class=a></span> <i></i></div>'
w w15 '<div><span><span class=a></span> </span><i></i></div>'
w w16 '<div style="text-align:center"><span class=b>X</span> <span class=r></span></div>'
w w17 '<div style="width:60px;text-align:right"><span class=b>XX</span> <span class=a></span><span class=b>XX</span></div>'
w w18 '<div style="width:60px;text-align:right"><span class=b>XX</span><span class=a></span> <span class=b>XX</span></div>'
w w19 '<div><span class=b>X</span> <span class=f></span> <span class=f></span> <i></i></div>'
w w20 '<div><span class=b>X</span><br><span class=a></span> <i></i></div>'
w w21 '<div style="text-align:right"><span class=b>X</span> <span class=a></span><br><i></i></div>'
w w22 '<div style="width:60px"><span class=b>XX</span><span class=a></span> <span class=b>XX</span></div>'
w w23 '<div><span class=a></span>  <span class=a></span> <span class=b>X</span></div>'
w w24 '<div style="white-space:pre-line"><span class=a></span> <i></i></div>'
w w25 '<div style="width:100px;text-align:justify"><span class=b>X</span> <span class=a></span> <span class=b>X</span> <span class=b>XXXX</span></div>'
w w26 '<div><span class=b>X</span><span class=a></span> <span class=a></span><i></i></div>'
for f in ${@:-w1 w2 w3 w4 w5 w6 w7 w8 w9 w10 w11 w12 w13 w14 w15 w16 w17 w18 w19 w20 w21 w22 w23 w24 w25 w26}; do
  python3 $S/boxes.py $S/fx/$f.html base=$S/base ${CUR:+cur=$CUR}
done
