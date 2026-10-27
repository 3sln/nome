#!/usr/bin/env python3
"""D1185 Position3 3.4 cases, independent inset/position-box arithmetic."""
from pathlib import Path
import json
root=Path(__file__).resolve().parents[2]/'test/acceptance';out=root/'stickyinput';out.mkdir(exist_ok=True)
red='background:rgb(240,20,40);';probe=lambda css='',w=80,h=20:f'<div id=probe style="position:sticky;{red}width:{w}px;height:{h}px;{css}"></div>'
spacer=lambda n:f'<div style="height:{n}px"></div>'
scenes=[]
def add(name,body,rect,reason):scenes.append(dict(name=name,html=body,rect=rect,reason=reason))
add('top first',probe('top:20px'),[0,20,80,20],'view top20, normal0; +20 within CB0..180')
add('top later',spacer(60)+probe('top:20px'),[0,60,80,20],'normal60 already inward of top20')
add('relative control',spacer(60)+probe('position:relative;top:20px'),[0,80,80,20],'relative adds20 to normal60')
add('static control',probe('position:static;top:20px'),[0,0,80,20],'static ignores insets')
add('auto insets',spacer(60)+probe(),[0,60,80,20],'both auto means no sticky shift')
add('negative top',probe('top:-20px'),[0,0,80,20],'normal0 already inward of top-20')
add('containing block caps shift','<div style="height:30px">'+probe('top:20px')+'</div>',[0,10,80,20],'CB end30 minus border height20 caps requested +20 at +10')
add('containing block starts later',spacer(40)+'<div style="height:100px">'+probe('top:20px')+'</div>',[0,40,80,20],'normal40 already exceeds root inset20')
for value,y in [('hidden',60),('auto',60),('scroll',60),('clip',40),('visible',40)]:
 add('overflow '+value,spacer(40)+'<div style="overflow:'+value+';height:80px"><div style="height:160px">'+probe('top:20px')+'</div></div>',[0,y,80,20],('scrollport top40 + inset20' if y==60 else 'non-scroll container; root top20 already satisfied'))
add('containing block limits larger inset',spacer(40)+'<div style="height:30px">'+probe('top:80px')+'</div>',[0,50,80,20],'normal40; desired80 capped at CBend70-height20=50')
add('bottom first page',spacer(150)+probe('bottom:20px'),[0,140,80,20],'view end160 requires border end<=160; normal150 shifts-10')
add('bottom already inside',spacer(60)+probe('bottom:20px'),[0,60,80,20],'normal end80 precedes view end160')
add('both vertical insets',spacer(150)+probe('top:20px;bottom:30px'),[0,130,80,20],'view end150 limits top to130')
add('oversized view rectangle',probe('top:20px;bottom:20px',80,150),[0,20,80,150],'end inset reduces20 to10 so view height150 fits box; top20')
add('left inset',probe('left:20px'),[20,0,80,20],'normal left0 shifts to view left20')
add('right inset',probe('margin-left:200px;right:20px',40,20),[200,0,40,20],'authored200px start margin fills the position box and prevents leftward movement')
add('LTR weak end',probe('left:20px;right:20px',220,20),[20,0,220,20],'view width200 expands to220 by reducing right inset to0')
add('RTL weak end','<div style="direction:rtl;height:180px">'+probe('left:20px;right:20px;margin-right:20px',220,20)+'</div>',[0,0,220,20],'RTL weak end is left; its effective inset reduces to0')
add('percentage top',probe('top:10%'),[0,18,80,20],'Position3 3.1:10% of the relevant scrollport height180 is18')
add('auto margins constrain','<div style="height:180px">'+probe('margin:0 auto;right:100px')+'</div>',[60,0,80,20],'auto margins contribute zero to the sticky constraint; right edge160 shifts to140')
add('border padding scrollport',spacer(40)+'<div style="overflow:hidden;width:160px;height:80px;border:5px solid black;padding:10px"><div style="height:160px">'+probe('top:20px;left:20px')+'</div></div>',[35,75,80,20],'Chrome print scroll-origin compatibility: content origin15,55 plus20; original padding-edge25,65 expectation is retained separately')
add('percentage ignores containing block height','<div style="height:100px">'+probe('top:10%')+'</div>',[0,18,80,20],'scrollport180 rather than CB100 supplies the18px percentage')
add('scrollport percentage',spacer(40)+'<div style="overflow:hidden;height:80px"><div style="height:160px">'+probe('top:25%')+'</div></div>',[0,60,80,20],'25% of scrollport80 is20 added to its40px origin')
add('branching percentage inset',probe('top:clamp(10px,10%,30px)'),[0,18,80,20],'clamp(10,18,30)=18 at the scrollport basis')
add('nested sticky offsets','<div style="position:sticky;top:20px;height:100px">'+probe('top:30px')+'</div>',[0,30,80,20],'ancestor20 followed by child additional10 reaches root top30')
add('relative ancestor changes normal position','<div style="position:relative;top:40px;height:100px">'+probe('top:20px')+'</div>',[0,40,80,20],'relative ancestor already places sticky border inside top20')
add('padding scrollport percentage',spacer(40)+'<div style="overflow:hidden;width:160px;height:80px;border:5px solid black;padding:10px"><div style="height:160px">'+probe('top:25%;left:25%')+'</div></div>',[55,75,80,20],'Chrome print compatibility uses content-box160×80 rather than normative padding-box180×100; origin15,55 plus40,20')
add('padding scrollport bottom percentage',spacer(40)+'<div style="overflow:hidden;width:160px;height:80px;border:5px solid black;padding:10px"><div style="height:160px">'+spacer(90)+probe('bottom:25%')+'</div></div>',[15,95,80,20],'Chrome print compatibility: content-box height80 supplies bottom20; content end135 minus20 minus box20 =95')
style='@font-face{font-family:Acceptance;src:url(../fonts/LiberationSansBold.ttf)}@page{size:240px 180px;margin:0}html,body{margin:0;font:12px Acceptance}.case{height:180px}'
for i,c in enumerate(scenes):
 (out/f'case-{i:02d}.html').write_text('<!doctype html><html lang=en><style>'+style+'</style><body><span style="position:absolute;left:210px;top:150px">S</span><section class=case>'+c['html']+'</section></body></html>')
(out/'cases.json').write_text(json.dumps(scenes,indent=2)+'\n')
# These print probes test pagination separately from each one-page case.
multiple={
 'two-top':'<section class=case>'+probe('top:20px')+'</section><section class=case>'+probe('top:20px')+'</section>',
 'bottom-before-next':'<section class=case>'+spacer(150)+probe('bottom:20px')+'</section><section class=case></section>',
 'bottom-after-first':'<section class=case></section><section class=case>'+spacer(150)+probe('bottom:20px')+'</section>',
 'fragmented':'<section style="height:360px">'+probe('top:20px',80,220)+'</section>'}
for name,body in multiple.items():(out/(name+'.html')).write_text('<!doctype html><html lang=en><style>'+style+'</style><body><span style="position:absolute;left:210px;top:150px">S</span>'+body+'</body></html>')
print(len(scenes),'sticky scenes')
