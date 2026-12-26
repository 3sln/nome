import sys
# patch.py TREE: marks and an arena inventory around the first cascade of
# `Engine::cascade` (the Rust host), for D1912's before/after.
T=sys.argv[1]
p=T+'/port.rs'; s=open(p).read()
p=T+'/nome_api.rs'; s=open(p).read()
a=s.index('    fn cascade(&self, d: &mut Document) {')
k=s.index('        self.cascade_once(d);\n', a)
cw=' + '.join('crate::port::cells_capacity(&d.cw[%d])' % i for i in (0,1,7,9,10))
cwb=''
if 'cwb: [port::Cells;' in s:
    cwb=' + '.join('crate::port::cells_capacity(&d.cwb[%d])' % i for i in range(6))
stat='"-"' if not cwb else 'format!("batches={} peak_cells={} dropped={}", crate::nome::cascadeloop::cw_batch_stat(&mut d.cwb[6], 5), crate::nome::cascadeloop::cw_batch_stat(&mut d.cwb[6], 6), crate::nome::cascadeloop::cw_batch_stat(&mut d.cwb[6], 8))'
line=('        crate::peak_alloc::mark("cascade-begin");\n        self.cascade_once(d);\n'
      '        { let mb = |x: usize| x as f64 / 1048576.0; let w = %s; let b = %s; '
      'eprintln!("inv cascade-end kept(cel+cmt+cor+kp+kn) {:.1} batchkept {:.1} style {:.1} cw6 {:.1} mapped_now {:.1} stat {}", mb(w), mb(b), mb(crate::port::cells_capacity(&d.style)), mb(crate::port::cells_capacity(&d.cw[6])), mb(crate::port::mapped_bytes().0), STAT); }\n'
      '        crate::peak_alloc::mark("cascade-end");\n') % (cw, cwb or '0usize')
line=line.replace('STAT', stat)
s=s[:k]+line+s[k+len('        self.cascade_once(d);\n'):]
open(p,'w').write(s)
p=T+'/port.rs'; s=open(p).read()
if 'pub fn cells_capacity' not in s:
    s+='''
pub fn cells_capacity(c: &Cells) -> usize { c.v.capacity() * 4 }
'''
open(p,'w').write(s)
print('patched')
