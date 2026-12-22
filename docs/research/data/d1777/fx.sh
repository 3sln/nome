#!/bin/bash
# D1777 fixtures: B25 leftovers (1) (ii) -- a column's stopped items' rests
S=$(cd "$(dirname "$0")" && pwd)
mkdir -p $S/fx
P='<!doctype html><style>@page{size:300px 200px;margin:20px}body{margin:0}.b{background:blue}.g{background:lime}.r{background:red}.y{background:yellow}.k{background:black}</style>'
w(){ printf '%s%s\n' "$P" "$2" > $S/fx/$1.html; }
# s1: D1531's third column fixture: a 100px column, a 50px item holding 350px, a 20px item, a 20px item holding 300px
w s1 '<div style="height:100px;display:flex;flex-direction:column"><div style="height:50px;flex:none"><div class=b style="height:350px"></div></div><div class=r style="height:20px;flex:none"></div><div style="height:20px;flex:none"><div class=g style="height:300px"></div></div></div>'
# s2: auto-height column, the same items
w s2 '<div style="display:flex;flex-direction:column"><div style="height:50px;flex:none"><div class=b style="height:350px"></div></div><div class=r style="height:20px;flex:none"></div><div style="height:20px;flex:none"><div class=g style="height:300px"></div></div></div>'
# s3: two stopped items of different widths, both visible: blue 200px wide, lime 100px wide on top
w s3 '<div style="height:100px;display:flex;flex-direction:column"><div style="height:50px;flex:none"><div class=b style="height:350px;width:200px"></div></div><div style="height:20px;flex:none"><div class=g style="height:300px;width:100px"></div></div></div>'
# s4: what follows the column goes after the tallest rest
w s4 '<div style="height:100px;display:flex;flex-direction:column"><div style="height:50px;flex:none"><div class=b style="height:350px;width:200px"></div></div><div style="height:20px;flex:none"><div class=g style="height:200px;width:100px"></div></div></div><div class=y style="height:20px"></div>'
# s5: the second rest is the taller one
w s5 '<div style="height:100px;display:flex;flex-direction:column"><div style="height:50px;flex:none"><div class=b style="height:200px;width:200px"></div></div><div style="height:20px;flex:none"><div class=g style="height:400px;width:100px"></div></div></div><div class=y style="height:20px"></div>'
# s6: a gap and margins between the items
w s6 '<div style="height:120px;display:flex;flex-direction:column;gap:10px"><div style="height:50px;flex:none;margin-top:5px"><div class=b style="height:350px;width:200px"></div></div><div style="height:20px;flex:none;margin-top:5px"><div class=g style="height:300px;width:100px"></div></div></div>'
# s7: three stopped items over three pages
w s7 '<div style="height:100px;display:flex;flex-direction:column"><div style="height:30px;flex:none"><div class=b style="height:500px;width:240px"></div></div><div style="height:30px;flex:none"><div class=g style="height:450px;width:160px"></div></div><div style="height:30px;flex:none"><div class=r style="height:400px;width:80px"></div></div></div>'
# s8: a stopped item and a later one that does not stop (fits, its content too)
w s8 '<div style="height:100px;display:flex;flex-direction:column"><div style="height:50px;flex:none"><div class=b style="height:350px;width:200px"></div></div><div style="height:20px;flex:none"><div class=g style="height:20px;width:100px"></div></div><div style="height:20px;flex:none"><div class=r style="height:300px;width:50px"></div></div></div>'
# s9: auto-height column, then a block after it
w s9 '<div style="display:flex;flex-direction:column"><div style="height:50px;flex:none"><div class=b style="height:350px;width:200px"></div></div><div style="height:20px;flex:none"><div class=g style="height:300px;width:100px"></div></div></div><div class=y style="height:20px"></div>'
# s10: the column has a border: the rests start below no block-start border (not cloned)
w s10 '<div style="height:100px;display:flex;flex-direction:column;border:5px solid black"><div style="height:50px;flex:none"><div class=b style="height:350px;width:200px"></div></div><div style="height:20px;flex:none"><div class=g style="height:300px;width:100px"></div></div></div>'
# s11: box-decoration-break: clone, the rests start below the cloned border
w s11 '<div style="height:100px;display:flex;flex-direction:column;border:5px solid black;box-decoration-break:clone"><div style="height:50px;flex:none"><div class=b style="height:350px;width:200px"></div></div><div style="height:20px;flex:none"><div class=g style="height:300px;width:100px"></div></div></div>'
# c1: D1531's control: a later item that does not fit the page after the cut item
w c1 '<div style="height:100px;display:flex;flex-direction:column"><div style="height:50px;flex:none"><div class=b style="height:350px;width:200px"></div></div><div class=r style="height:200px;flex:none;width:100px"></div></div><p class=g>x</p>'
# c2: the same with a 120px later item (fits a fresh page)
w c2 '<div style="height:100px;display:flex;flex-direction:column"><div style="height:50px;flex:none"><div class=b style="height:350px;width:200px"></div></div><div class=r style="height:120px;flex:none;width:100px"></div></div>'
# c3: auto-height column, a later 120px item
w c3 '<div style="display:flex;flex-direction:column"><div style="height:50px;flex:none"><div class=b style="height:350px;width:200px"></div></div><div class=r style="height:120px;flex:none;width:100px"></div></div>'
# c4: D1433's flex-basis row
w c4 '<div style="display:flex;flex-direction:column"><div class=b style="height:150px"></div><div style="flex-basis:10px;min-height:0"><div class=r style="height:150px"></div><div class=r style="height:150px"></div></div><div class=g style="height:100px"></div></div>'
# c5: cut item, a 120px item crossing the room, a 20px item after it
w c5 '<div style="height:100px;display:flex;flex-direction:column"><div style="height:50px;flex:none"><div class=b style="height:350px;width:200px"></div></div><div class=r style="height:120px;flex:none;width:100px"></div><div class=g style="height:20px;flex:none;width:50px"></div></div>'
# c6: cut item, then a later item with content crossing the room
w c6 '<div style="height:100px;display:flex;flex-direction:column"><div style="height:50px;flex:none"><div class=b style="height:350px;width:200px"></div></div><div style="flex:none;width:100px"><div class=r style="height:60px"></div><div class=y style="height:60px"></div></div><div class=g style="height:20px;flex:none;width:50px"></div></div>'
# c7: auto column, cut item, later item with content crossing the room
w c7 '<div style="display:flex;flex-direction:column"><div style="height:50px;flex:none"><div class=b style="height:350px;width:200px"></div></div><div style="flex:none;width:100px"><div class=r style="height:60px"></div><div class=y style="height:60px"></div></div><div class=g style="height:20px;flex:none;width:50px"></div></div>'
# s13: the stopped items have backgrounds of their own (their boxes end on page one)
w s13 '<div style="height:100px;display:flex;flex-direction:column"><div class=y style="height:50px;flex:none"><div class=b style="height:350px;width:200px"></div></div><div class=k style="height:20px;flex:none"><div class=g style="height:300px;width:100px"></div></div></div>'
# s14: an auto-height stopped item (its box is its content: it breaks in-flow) and a later one
w s14 '<div style="height:100px;display:flex;flex-direction:column"><div class=y style="height:50px;flex:none"><div class=b style="height:350px;width:200px"></div></div><div class=k style="flex:none;height:20px"><div class=g style="height:300px;width:100px"></div></div><div class=r style="height:20px;flex:none;width:30px"></div></div>'
# b1: block flow: a 20px box at 70px holding 300px
w b1 '<div class=y style="height:70px"></div><div class=k style="height:20px"><div class=g style="height:300px;width:100px"></div></div>'
# b2: the same box as a column's only cut item
w b2 '<div class=y style="height:70px"></div><div style="display:flex;flex-direction:column"><div class=k style="height:20px;flex:none"><div class=g style="height:300px;width:100px"></div></div></div>'
# b3: as a definite column's item after a 70px item
w b3 '<div style="display:flex;flex-direction:column;height:100px"><div class=y style="height:70px;flex:none"></div><div class=k style="height:20px;flex:none"><div class=g style="height:300px;width:100px"></div></div></div>'
# b4: the same box as a flex row's item
w b4 '<div class=y style="height:70px"></div><div style="display:flex"><div class=k style="height:20px;width:200px"><div class=g style="height:300px;width:100px"></div></div></div>'
# b5: as a grid item
w b5 '<div class=y style="height:70px"></div><div style="display:grid"><div class=k style="height:20px"><div class=g style="height:300px;width:100px"></div></div></div>'
# b6: as a flow-root
w b6 '<div class=y style="height:70px"></div><div class=k style="display:flow-root;height:20px"><div class=g style="height:300px;width:100px"></div></div>'
# c4b: c4 as block flow (a 10px block holding 300px)
w c4b '<div><div class=b style="height:150px"></div><div style="height:10px"><div class=r style="height:150px"></div><div class=r style="height:150px"></div></div><div class=g style="height:100px"></div></div>'
# c4c: c4 with the item's height 10px and flex:none
w c4c '<div style="display:flex;flex-direction:column"><div class=b style="height:150px"></div><div style="height:10px;flex:none"><div class=r style="height:150px"></div><div class=r style="height:150px"></div></div><div class=g style="height:100px"></div></div>'
# c4d: c4c with the item at 140px (box inside the room, the green after it crossing)
w c4d '<div style="display:flex;flex-direction:column"><div class=b style="height:140px"></div><div style="height:10px;flex:none"><div class=r style="height:150px;width:100px"></div><div class=r style="height:150px;width:100px"></div></div><div class=g style="height:100px;width:50px"></div></div>'
# b7: (control) a row item whose own height crosses the room carries it (D1686)
w b7 '<div class=y style="height:70px"></div><div style="display:flex"><div class=k style="height:150px;width:200px"><div class=g style="height:300px;width:100px"></div></div></div>'
# b8: a row item with a bottom border and padding, its box inside the room
w b8 '<div class=y style="height:70px"></div><div style="display:flex"><div class=k style="height:20px;width:200px;padding-top:5px;border-bottom:10px solid red"><div class=g style="height:300px;width:100px"></div></div></div>'
# b9: a row of two items, the second's box ending inside the room
w b9 '<div class=y style="height:70px"></div><div style="display:flex"><div class=b style="height:40px;width:50px"></div><div class=k style="height:20px;width:200px"><div class=g style="height:300px;width:100px"></div></div></div><div class=r style="height:20px"></div>'
# b10: a grid item in a two-column grid with a block after the grid
w b10 '<div class=y style="height:70px"></div><div style="display:grid;grid-template-columns:200px 50px"><div class=k style="height:20px"><div class=g style="height:300px;width:100px"></div></div><div class=b style="height:40px"></div></div><div class=r style="height:20px"></div>'
# b11: b7 as a grid item
w b11 '<div class=y style="height:70px"></div><div style="display:grid;grid-template-columns:200px"><div class=k style="height:150px"><div class=g style="height:300px;width:100px"></div></div></div>'
# b12: b7 as a column item
w b12 '<div class=y style="height:70px"></div><div style="display:flex;flex-direction:column"><div class=k style="height:150px;flex:none;width:200px"><div class=g style="height:300px;width:100px"></div></div></div>'
# b13: b7 as a block
w b13 '<div class=y style="height:70px"></div><div class=k style="height:150px;width:200px"><div class=g style="height:300px;width:100px"></div></div>'
# cl1: a cloned 100px block whose child overflows (spent continuation)
w cl1 '<div style="height:100px;border:5px solid black;box-decoration-break:clone"><div class=b style="height:350px;width:200px"></div></div>'
# cl2: the same as a flow-root
w cl2 '<div style="display:flow-root;height:100px;border:5px solid black;box-decoration-break:clone"><div class=b style="height:350px;width:200px"></div></div>'
# cl3: the same as a column
w cl3 '<div style="display:flex;flex-direction:column;height:100px;border:5px solid black;box-decoration-break:clone"><div style="height:50px;flex:none"><div class=b style="height:350px;width:200px"></div></div></div>'
# s12: text lines in the stopped items
w s12 '<div style="height:100px;display:flex;flex-direction:column;font:20px/20px monospace;color:transparent"><div style="height:50px;flex:none"><div class=b style="width:200px">x<br>x<br>x<br>x<br>x<br>x<br>x<br>x<br>x<br>x<br>x<br>x<br>x<br>x<br>x</div></div><div style="height:20px;flex:none"><div class=g style="width:100px">x<br>x<br>x<br>x<br>x<br>x<br>x<br>x<br>x<br>x<br>x<br>x</div></div></div>'
