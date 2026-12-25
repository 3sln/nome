import glob,re,sys
# agg.py FILES...: per arena over the census files at project-doc: cells, nodes, rows not a function of the class
tot={}; nodes=0; classes=0
for f in sys.argv[1:]:
    for l in open(f):
        if not l.startswith('census project-doc'): continue
        m=re.match(r'census project-doc nodes (\d+) classes (\d+)',l)
        if m: nodes+=int(m.group(1)); classes+=int(m.group(2)); continue
        w=l.split()
        name=w[2]
        kv={}
        for i in range(3,len(w)-1):
            if re.match(r'^[a-z_A-Z/]+$',w[i]) and re.match(r'^-?[\d.]+$',w[i+1]): kv[w[i]]=float(w[i+1])
        t=tot.setdefault(name,{})
        for k,v in kv.items(): t[k]=t.get(k,0)+v
print('nodes',nodes,'classes',classes)
for n,t in tot.items():
    lm=t.get('len',0)*4/1048576 if 'len' in t else t.get('len_mib',0)
    print('%-22s len_mib %.3f B/node %.2f not_class_fn %s distinct %s %s'%(n,lm,lm*1048576/max(nodes,1),int(t.get('not_class_fn',t.get('nodes_not_class_fn',t.get('nodes_with_block_not_class_fn',-1)))),int(t.get('distinct',t.get('distinct_node_sets',t.get('distinct_block_contents',-1)))), ' '.join('%s=%g'%(k,v) for k,v in t.items() if k in ('rows','sparse_rows','blocks','distinct_runs','elements','buckets','links'))))
