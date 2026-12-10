#!/bin/bash
# D1605 fixtures: Ahem 20px/1 (a space is 20px); blue (B) 10px inline-block, lime (L) text.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1605
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}i{display:inline-block;width:10px;height:10px;background:blue}.b{background:lime}.a{position:absolute}.f{float:left}.r{float:right}.k{display:inline-block}</style>'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
w c1 '<div dir=rtl style="width:100px;text-align:center"><span class=b>X</span><span class=a><i></i></span></div>'
w c2 '<div dir=rtl style="width:200px"><span style="float:right;width:50px;height:50px;background:yellow"></span><span class=b>X</span><span class=a><i></i></span></div>'
w c3 '<div style="writing-mode:vertical-rl;height:100px;text-align:end"><span class=b>X</span><span class=a><i></i></span></div>'
w c4 '<div style="width:100px;text-align:right"><span class=b>X</span><span class=a style="left:0"><i></i></span></div>'
w c5 '<div style="width:100px;text-align:right"><span class=b>X</span><span style="padding:0 10px"><span class=a><i></i></span></span></div>'
w c6 '<div style="width:100px;text-align:center"><span class=b>X</span><span class=a><i></i></span><br><span class=b>XXX</span><span class=a><i></i></span></div>'
w c8 '<div style="width:100px"><span class=b>X</span><span style="padding:0 10px"><span class=a><i></i></span></span></div>'
w c9 '<div style="width:100px"><span class=b>X</span><span style="padding:0 10px"><span class=a><i></i></span>X</span></div>'
w c10 '<div style="writing-mode:vertical-rl;height:100px"><span class=b>X</span><span class=a><i></i></span></div>'
w g1 '<div style="width:60px;margin-left:100px;text-align:right"><span class=b>XXXXX</span></div>'
w g2 '<div style="width:60px;margin-left:100px;text-align:center"><span class=b>XXXXX</span></div>'
w g3 '<div dir=rtl style="width:60px;margin-left:100px;text-align:left"><span class=b>XXXXX</span></div>'
for f in ${@:-c1 c2 c3 c4 c5 c6 c8 c9 c10 g1 g2 g3}; do
  python3 $S/boxes.py $S/fx/$f.html base=$S/base ${CUR:+cur=$CUR}
done
