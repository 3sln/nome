# engine rows for D1608/D1609: (name, desc, head, body); writes 400x200 fixtures when run
import os
OC='.r{background:red}.b{background:blue}.g{background:green}.y{background:yellow}.k{background:black}body{line-height:20px}'
R='<div class=r style="height:150px"></div>'
Y='<div class=y style="width:50px;border-top:5px solid blue;border-bottom:5px solid black">a</div>'
B6='<div class=b style="grid-row:span 2">a<br>b<br>c<br>d<br>e<br>f</div>'
ROWS=[
('e55a',"D1608 a stretched item finished on a split one-line row's first page: its block-end border drawn once, on the row's last page, its block-start border not again (nx5: both pages had a bottom border, the second a top one; Chrome the same)",OC,R+'<div style="display:flex"><div class=g style="width:50px;height:100px"></div>'+Y+'</div>'),
('e55b',"D1608 and a grid item of a split row (Chrome the same)",OC,R+'<div style="display:grid;grid-template-columns:50px 50px"><div class=g style="height:100px"></div>'+Y+'</div>'),
('e55c',"D1608 and an item of a wrapping row's split line (Chrome the same)",OC,'<div class=r style="height:130px"></div><div style="display:flex;flex-wrap:wrap;width:100px"><div class=k style="width:100px;height:20px"></div><div class=g style="width:50px;height:100px"></div>'+Y+'</div>'),
('e55d',"D1608 and a flex container item (nx4; Chrome the same)",OC,R+'<div style="display:flex"><div class=g style="width:50px;height:100px"></div><div class=y style="display:flex;width:50px;border-top:5px solid blue;border-bottom:5px solid black">a</div></div>'),
('e55e',"D1608 and a column flex container item laid out at its stretched size, cut at the room (s55c; Chrome the same)",OC,R+'<div style="display:flex"><div class=g style="width:50px;height:100px"></div><div class=y style="display:flex;flex-direction:column;width:50px;border-bottom:5px solid black"><div>a</div></div></div>'),
('e55h',"D1608 and one with a min-height its stretch passed: the continuation takes none of it again (Chrome the same)",OC,R+'<div style="display:flex"><div class=g style="width:50px;height:100px"></div><div class=y style="width:50px;min-height:60px;border-bottom:5px solid black">a</div></div>'),
('e55i',"D1608 and a grid item whose content reaches the room exactly, so the stretch does not grow it there (Chrome the same)",OC,R+'<div style="display:grid;grid-template-columns:50px 50px"><div class=g style="height:100px"></div><div class=y style="border-bottom:10px solid black">a<br>b</div></div>'),
('e55j',"D1608 and the same in a flex row (Chrome the same)",OC,R+'<div style="display:flex"><div class=g style="width:50px;height:100px"></div><div class=y style="width:50px;border-bottom:10px solid black">a<br>b</div></div>'),
('e55k',"D1608 (control) a sliced monolithic stretched item of a row no page holds keeps its slice (D1531; as main, Chrome moves the row to the next page, D1296's kept difference)",OC,R+'<div style="display:flex"><div class=g style="width:50px;height:300px"></div><div class=y style="width:50px;overflow:hidden;border-bottom:10px solid black"><div style="height:250px"><div class=b style="height:20px;margin-top:100px"></div></div></div></div>'),
('e55f',"D1608 (control) an item of a wrapping row's earlier line, the row broken between its lines, keeps its border on the first page (Chrome the same)",OC,'<div class=r style="height:50px"></div><div style="display:flex;flex-wrap:wrap;width:100px"><div class=g style="width:50px;height:100px"></div>'+Y+'<div class=b style="width:100px;height:100px;break-inside:avoid"></div></div>'),
('e55g',"D1608 (control) a stretched item of a row no break splits is whole (Chrome the same)",OC,'<div style="display:flex"><div class=g style="width:50px;height:100px"></div>'+Y+'</div>'),
('e56a',"D1609 a grid band whose lower item can place one line in the room but whose orphans refuse it breaks between its rows (moved whole; Chrome the same, its spanning continuation 30px shorter)",OC,'<div class=r style="height:100px"></div><div style="display:grid;grid-template-columns:100px 100px">'+B6+'<div class=y style="height:70px"></div><div class=g>a<br>b<br>c<br>d</div></div>'),
('e56c',"D1609 and orphans: 3 refusing two lines (moved whole; Chrome the same, its spanning continuation 50px shorter)",OC,'<div class=r style="height:100px"></div><div style="display:grid;grid-template-columns:100px 100px">'+B6+'<div class=y style="height:50px"></div><div class=g style="orphans:3">a<br>b<br>c<br>d</div></div>'),
('e56b',"D1609 (control) orphans: 1 lets the lower item break after its one line, as main (Chrome breaks it there too, the rows' continuation 10px taller)",OC,'<div class=r style="height:100px"></div><div style="display:grid;grid-template-columns:100px 100px">'+B6+'<div class=y style="height:70px"></div><div class=g style="orphans:1">a<br>b<br>c<br>d</div></div>'),
]
if __name__ == '__main__':
    d = os.path.dirname(os.path.abspath(__file__)) + '/fx/e/'
    os.makedirs(d, exist_ok=True)
    for n, _, h, b in ROWS:
        open(d + n + '.html', 'w').write('<!doctype html><style>@page{size:400px 200px;margin:0}body{margin:0;font:20px/30px monospace;color:transparent}p{margin:0}' + h + '</style>' + b)
    print(len(ROWS))
