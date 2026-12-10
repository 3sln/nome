import sys,re
p='kin/blocklayout.kin';t=open(p).read()
out=[];n=0
for name in ('bl-flex-line-forced','bl-grid-row-forced'):
    i=t.index('(defn ^I32 '+name+' ');j=t.index('(return 0))',i)
    seg=t[i:j];n+=seg.count('(return 1)');t=t[:i]+seg.replace('(return 1)','(return 0)')+t[j:]
assert n==4,n
open(p,'w').write(t);print('mutated',n)
