import sys, subprocess, html.parser, os
drv, src, out = sys.argv[1], sys.argv[2], sys.argv[3]
R = os.getcwd()
class N:
    def __init__(s, tag, attrs): s.tag=tag; s.attrs=list(attrs); s.kids=[]
VOID={'br','img','hr','meta','link','input','col','wbr'}
class P(html.parser.HTMLParser):
    def __init__(s):
        super().__init__(convert_charrefs=False); s.root=N('#root',[]); s.st=[s.root]; s.pre=''
    def handle_decl(s,d): s.pre='<!'+d+'>'
    def handle_starttag(s,t,a):
        n=N(t,a); s.st[-1].kids.append(n)
        if t not in VOID: s.st.append(n)
    def handle_startendtag(s,t,a): s.st[-1].kids.append(N(t,a))
    def handle_endtag(s,t):
        for i in range(len(s.st)-1,0,-1):
            if s.st[i].tag==t: del s.st[i:]; break
    def handle_data(s,d): s.st[-1].kids.append(d)
    def handle_entityref(s,n): s.st[-1].kids.append('&%s;'%n)
    def handle_charref(s,n): s.st[-1].kids.append('&#%s;'%n)
def ser(n):
    if isinstance(n,str): return n
    if n.tag=='#root': return ''.join(ser(k) for k in n.kids)
    a=''.join(' %s="%s"'%(k,v.replace('"','&quot;')) if v is not None else ' '+k for k,v in n.attrs)
    if n.tag in VOID: return '<%s%s>'%(n.tag,a)
    return '<%s%s>%s</%s>'%(n.tag,a,''.join(ser(k) for k in n.kids),n.tag)
p=P(); p.feed(open(src).read()); root=p.root; pre=p.pre
def doc(): return pre+ser(root)
def bad():
    open(out+'.try.html','w').write(doc())
    e=dict(os.environ, NOME_LIMIT_PAGES=os.environ.get('RLIM','300'))
    r=subprocess.run([R+'/kin/scripts/cap',os.environ.get('RCAP','15'),drv,'--base=https://example.org/d/','--root='+R+'/test','--stage=render',out+'.try.html'],env=e,capture_output=True)
    ok = os.environ.get('RPRED','pages limit').encode() in r.stderr
    if ok: open(out,'w').write(doc())
    return ok
assert bad()
def nodes(n):
    if isinstance(n,str): return
    for i,k in enumerate(n.kids):
        yield n,i
        yield from nodes(k)
KEEP=('html','head','body','style')
def chunks(n):
    if isinstance(n,str): return
    kids=n.kids
    sz=max(1,len(kids)//2)
    while sz>=1:
        i=0
        while i<len(n.kids):
            seg=n.kids[i:i+sz]
            if any((not isinstance(k,str)) and k.tag in KEEP for k in seg): i+=sz; continue
            n.kids[i:i+sz]=[]
            if bad(): pass
            else: n.kids[i:i]=seg; i+=sz
        if sz==1: break
        sz//=2
    for k in list(n.kids): chunks(k)
chunks(root)
changed=True
while changed:
    changed=False
    for par,i in list(nodes(root)):
        if i>=len(par.kids): continue
        k=par.kids[i]
        if not isinstance(k,str) and k.tag in KEEP: continue
        if k=='': continue
        par.kids[i]=''
        if bad(): changed=True
        else: par.kids[i]=k
    again=True
    while again:
        again=False
        for par,i in list(nodes(root)):
            if i>=len(par.kids): continue
            k=par.kids[i]
            if isinstance(k,str) or k.tag in KEEP: continue
            par.kids[i:i+1]=k.kids
            if bad(): changed=True; again=True; break
            else: par.kids[i:i+len(k.kids)]=[k]
    for par,i in list(nodes(root)):
        if i>=len(par.kids): continue
        k=par.kids[i]
        if isinstance(k,str):
            j=len(k.split(' '))-1
            while j>=0 and len(par.kids[i].split(' '))>1:
                old=par.kids[i]; ws=old.split(' ')
                if j<len(ws):
                    par.kids[i]=' '.join(ws[:j]+ws[j+1:])
                    if bad(): changed=True
                    else: par.kids[i]=old
                j-=1
            continue
        for ai,(an,av) in enumerate(k.attrs):
            if an!='style' or av is None: continue
            decls=[d.strip() for d in av.split(';') if d.strip()]
            j=0
            while j<len(decls):
                nd=decls[:j]+decls[j+1:]
                k.attrs[ai]=('style','; '.join(nd))
                if bad(): decls=nd; changed=True
                else: k.attrs[ai]=('style','; '.join(decls)); j+=1
    open(out,'w').write(doc())
print(doc())
