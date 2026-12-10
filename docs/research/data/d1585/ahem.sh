#!/bin/sh
# Ahem fixtures for D1585: writes fx/aN.html and compares chrome/base/cur blue boxes.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1585
mkdir -p $S/fx/fonts
cp /Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a14ba7d7f642bed0c/test/wpt/fonts/Ahem.ttf $S/fx/fonts/
H='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 400px;margin:0}body{margin:0;font:20px/1 Ahem;color:transparent}span{display:inline-block}</style>'
w(){ printf '%s%s\n' "$H" "$2" > $S/fx/$1.html; }
w a1 'X<span style="writing-mode:vertical-rl;background:blue">XXX</span>X'
w a2 'X<span style="writing-mode:vertical-rl">XXX</span>X<br><span style="width:10px;height:10px;background:blue;vertical-align:top"></span>'
w a3 '<div>X<span style="writing-mode:vertical-rl;background:blue;vertical-align:top">XXX XXX XXX XXX XXX XXX XXX</span></div>'
w a4 '<div style="height:100px">X<span style="writing-mode:vertical-rl;background:blue;vertical-align:top">XXX XXX XXX</span></div>'
w a5 '<div style="writing-mode:vertical-rl;height:200px">X<span style="writing-mode:horizontal-tb;background:blue">XXX</span>X</div>'
w a6 '<div style="writing-mode:vertical-rl;height:200px">X<span style="writing-mode:horizontal-tb;background:blue;width:60px;height:10px"></span>X</div>'
w a7 'X<span style="writing-mode:vertical-rl;background:blue;width:10px;height:60px"></span>X'
w a8 'X<span style="writing-mode:vertical-rl;margin-left:5px;margin-top:7px;background:blue">XX</span><span style="background:blue;width:10px;height:10px"></span>'
w a9 '<span style="background:blue;vertical-align:top">X<span style="writing-mode:vertical-rl">XX</span></span>'
w a10 'X<span style="background:blue">XXX</span>X'
w a11 'X<span style="writing-mode:vertical-lr;background:blue;padding:5px;border-left:3px solid blue">XX<br>X</span>X'
w a12 'X<span style="width:10px;height:80px;background:red"></span><span style="writing-mode:vertical-rl;background:blue;width:10px;height:60px"></span>X'
for f in ${@:-a1 a2 a3 a4 a5 a6 a7 a8 a9 a10 a11 a12}; do
  python3 $S/boxes.py $S/fx/$f.html base=$S/base cur=$S/cur | sed -E 's/ [KXG][0-9][^ ]*//g'
done
