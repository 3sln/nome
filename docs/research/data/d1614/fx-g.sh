#!/bin/bash
# D1614 fixtures: Ahem 20px/1; lime (L) text; an overflowing aligned line (css-text-3 7.1).
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1614
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}i{display:inline-block;width:10px;height:10px;background:blue}.b{background:lime}.y{background:yellow}.a{position:absolute}</style>'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
w g1 '<div style="width:60px;margin-left:100px;text-align:right"><span class=b>XXXXX</span></div>'
w g2 '<div style="width:60px;margin-left:100px;text-align:center"><span class=b>XXXXX</span></div>'
w g3 '<div dir=rtl style="width:60px;margin-left:100px;text-align:left"><span class=b>XXXXX</span></div>'
w g4 '<div dir=rtl style="width:60px;margin-left:100px;text-align:center"><span class=b>XXXXX</span></div>'
w g5 '<div dir=rtl style="width:60px;margin-left:100px"><span class=b>XXXXX</span></div>'
w g6 '<div style="width:60px;margin-left:100px;text-align:end"><span class=b>XXXXX</span></div>'
w g7 '<div dir=rtl style="width:60px;margin-left:100px;text-align:start"><span class=b>XXXXX</span></div>'
w g8 '<div style="width:60px;margin-left:100px;text-align:justify;text-align-last:right"><span class=b>XXXXX</span></div>'
w g9 '<div style="width:60px;margin-left:100px;text-align:right"><span class=b>XXXXX</span> <span class=y>X</span></div>'
w g10 '<div style="writing-mode:vertical-rl;height:60px;margin-top:100px;text-align:center"><span class=b>XXXXX</span></div>'
w g11 '<div style="writing-mode:vertical-lr;height:60px;margin-top:100px;text-align:right"><span class=b>XXXXX</span></div>'
w g12 '<table style="border-spacing:0;margin-left:100px"><tr><td style="width:60px;padding:0;text-align:center"><span class=b>XXXXX</span></td></tr></table>'
w g13 '<div style="width:60px;margin-left:100px;text-align:right"><span class=b>XXX</span><i></i><span class=y>XX</span></div>'
w g14 '<div style="width:60px;margin-left:100px;text-align:center"><span class=b>XXXXX</span><span class=a><i></i></span></div>'
w g15 '<div style="width:60px;margin-left:100px;text-align:-webkit-right"><span class=b>XXXXX</span></div>'
w g16 '<div style="width:60px;margin-left:100px;text-align:right"><a href="https://x.test/" class=b>XXXXX</a></div>'
w g17 '<div style="width:60px;margin-left:100px;text-align:right;text-decoration:underline;color:red"><span>XXXXX</span></div>'
w g18 '<div style="width:60px;margin-left:100px;text-align:right;padding-left:10px;text-indent:20px"><span class=b>XXXX</span></div>'
w g19 '<div style="width:100px;margin-left:100px;text-align:right"><span style="float:left;width:50px;height:20px;background:yellow"></span><span class=b>XXX</span></div>'
w g20 '<div style="width:60px;margin-left:100px;text-align:right;white-space:pre-wrap"><span class=b>XX</span>     </div>'
w g21 '<div style="width:60px;margin-left:100px;text-align:center"><span style="display:inline-block;width:100px;height:20px;background:lime"></span></div>'
w g22 '<div style="width:60px;margin-left:100px;text-align:right;white-space:pre-wrap"><span class=b>XXX</span>  </div>'
w g23 '<div style="width:60px;margin-left:100px;text-align:center;white-space:pre"><span class=b>XXXXX</span>   </div>'
w g24 '<div style="width:60px;margin-left:100px;text-align:right"><span class=b>XXX XXX</span></div>'
w g25 '<div style="width:70px;margin-left:100px;text-align:center"><span class=b>XXX XXX</span></div>'
w g26 '<div style="width:60px;margin-left:100px;text-align:right"><span class=b>XXXXX XX</span></div>'
for f in ${@:-g1 g2 g3 g4 g5 g6 g7 g8 g9 g10 g11 g12 g13 g14 g15 g16 g17 g18 g19 g20 g21 g22 g23 g24 g25 g26}; do
  python3 $S/boxes.py $S/fx/$f.html base=$S/base ${CUR:+cur=$CUR}
done
