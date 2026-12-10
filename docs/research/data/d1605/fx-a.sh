#!/bin/bash
# D1605 fixtures: Ahem 20px/1 (a space is 20px); blue (B) 10px inline-block, lime (L) text.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1605
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}i{display:inline-block;width:10px;height:10px;background:blue}.b{background:lime}.a{position:absolute}.f{float:left}.r{float:right}.k{display:inline-block}</style>'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
w a1 '<div style="width:60px;text-align:right"><span class=b>XX</span> <span class=a></span><span class=b>XX</span></div>'
w a2 '<div style="width:60px;text-align:center"><span class=b>XX</span> <span class=a></span><span class=b>XX</span></div>'
w a3 '<div style="width:100px;text-align:justify"><span class=b>X</span> <span class=b>X</span> <span class=a></span><span class=b>XXXX</span></div>'
w a4 '<div style="width:60px;text-align:right"><span class=b>XX</span> <span class=a><i></i></span><span class=b>XX</span></div>'
w a5 '<div style="width:60px;text-align:right"><span class=b>XX</span> <span class=k></span><span class=b>XX</span></div>'
w a6 '<div style="width:60px;text-align:right"><span class=b>XX</span> <span class=f></span><span class=b>XX</span></div>'
w a7 '<div style="width:60px;text-align:right"><span class=b>XX</span> <span class=a></span><span class=a></span><span class=b>XX</span></div>'
w a8 '<div style="width:60px;text-align:right;white-space:pre-wrap"><span class=b>XX</span> <span class=a></span><span class=b>XX</span></div>'
w a9 '<div style="width:60px;text-align:right"><span class=b>XX</span> <span class=a></span> <span class=b>XX</span></div>'
w a10 '<div style="width:60px;text-align:right"><span class=b>XX</span> <span><span class=a></span></span><span class=b>XX</span></div>'
w a11 '<div style="width:60px;text-align:right"><span class=b>XX</span> <span class=a></span><span class=b>XXXX</span></div>'
w a12 '<div style="width:80px;text-align:right"><span class=b>XX</span> <span class=a></span><span class=b>XX</span></div>'
for f in ${@:-a1 a2 a3 a4 a5 a6 a7 a8 a9 a10 a11 a12}; do
  python3 $S/boxes.py $S/fx/$f.html base=$S/base ${CUR:+cur=$CUR}
done
