#!/bin/bash
# D1605 fixtures: Ahem 20px/1 (a space is 20px); blue (B) 10px inline-block, lime (L) text.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1605
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}i{display:inline-block;width:10px;height:10px;background:blue}.b{background:lime}.a{position:absolute}.f{float:left}.r{float:right}.k{display:inline-block}</style>'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
w b1 '<div style="width:100px;text-align:right"><span class=b>X</span><span class=a><i></i></span></div>'
w b2 '<div style="width:100px;text-align:center"><span class=b>X</span><span class=a><i></i></span></div>'
w b3 '<div style="width:200px"><span style="float:left;width:50px;height:50px;background:yellow"></span><span class=b>X</span><span class=a><i></i></span></div>'
w b4 '<div style="width:100px;text-indent:30px"><span class=b>X</span><span class=a><i></i></span></div>'
w b5 '<div dir=rtl style="width:100px"><span class=b>X</span><span class=a><i></i></span></div>'
w b6 '<div style="width:100px;text-align:right"><span class=b>X</span><span class=a><i></i></span><br><span class=b>XX</span><span class=a><i></i></span></div>'
w b7 '<div style="width:120px;text-align:justify"><span class=b>X</span> <span class=b>X</span><span class=a><i></i></span> <span class=b>XXXX</span></div>'
w b8 '<div style="width:100px;text-align:right"><span class=a><i></i></span><span class=b>X</span></div>'
for f in ${@:-b1 b2 b3 b4 b5 b6 b7 b8}; do
  python3 $S/boxes.py $S/fx/$f.html base=$S/base ${CUR:+cur=$CUR}
done
