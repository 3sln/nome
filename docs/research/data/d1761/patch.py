import sys
W=sys.argv[1]
p=W+'/emitloop/emitloop.go'; s=open(p).read()
a='''		var margin int32 = epAppendPageTape(geo, base, page, tape)
'''
assert s.count(a)==1
s=s.replace(a,'''		probeB := port.CellsLen(tape)
		var margin int32 = epAppendPageTape(geo, base, page, tape)
		probeMargin(page, port.CellsLen(tape)-probeB)
''')
a='''		pdfdl.PdColourOps(tape, EpFlip(geo, prog, pg), imgrows, bgbase, pg, patterns, ops, gforms, gbytes, EpPageGeo(geo, prog, pg, pagectx.PcxGeoAreaLeft()), kseen, tags, xform, pics)
'''
assert s.count(a)==1
s=s.replace(a,a+'''		probePage(tape, ops, EpFlip(geo, prog, pg), imgrows, bgbase, pg, patterns, gforms, gbytes, EpPageGeo(geo, prog, pg, pagectx.PcxGeoAreaLeft()), kseen, tags, xform, pics)
''')
open(p,'w').write(s)
p=W+'/nome/document.go'; s=open(p).read()
a='''	paint := p.paintInputs(e, d)
	t, r := d.used()
'''
assert s.count(a)==1
s=s.replace(a,'''	probeArenas("emit-entry", p, d, nil)
	paint := p.paintInputs(e, d)
	probeArenas("paint-inputs", p, d, paint)
	t, r := d.used()
''')
open(p,'w').write(s)
