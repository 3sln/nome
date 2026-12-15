# D1697 probes: :nth() page groups opened by a grid/flex item or a table row.
import os
D=os.path.dirname(os.path.abspath(__file__))+'/fx/'
P='<!doctype html><style>@font-face{font-family:Ahem;src:url(fonts/Ahem.ttf)}@page{size:400px 200px;margin:0}@page wide{background:yellow}@page wide:nth(2){background:orange}body{margin:0;font:20px/1 Ahem;color:transparent}</style>'
B='<div style="height:20px;background:blue"></div>'
fx={
'g1':f'<div style="page:wide">{B}<div style="break-before:page">{B}</div></div>',
'g2':f'<div style="display:grid"><div style="page:wide">{B}<div style="break-before:page">{B}</div></div></div>',
'g3':f'{B}<div style="display:grid"><div style="page:wide">{B}<div style="break-before:page">{B}</div></div></div>',
'g4':f'{B}<table style="border-spacing:0"><tr style="page:wide"><td style="padding:0">{B}</td></tr><tr style="page:wide;break-before:page"><td style="padding:0">{B}</td></tr></table>',
'g5':f'{B}<div style="display:flex"><div style="page:wide;width:100px">{B}</div></div><div style="page:wide;break-before:page">{B}</div>',
'g6':f'{B}<div style="page:wide">{B}</div><div style="page:wide;break-before:page">{B}</div>',
'g7':f'{B}<div style="display:grid"><div style="page:wide;break-before:page">{B}<div style="break-before:page">{B}</div></div></div>',
'g8':f'{B}<div style="page:wide;break-before:page">{B}<div style="break-before:page">{B}</div></div>',
'g9':f'{B}<div style="display:flex"><div style="width:100px;page:wide;break-before:page">{B}<div style="break-before:page">{B}</div></div></div>',
}
for k,v in fx.items(): open(D+k+'.html','w').write(P+v+'\n')
