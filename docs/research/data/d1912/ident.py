import sys, subprocess, hashlib, os
# ident.py DRVDIR ARMS INPUT... : sha of --stage=render under several NOME_CASCADE_BATCH values
d=sys.argv[1]; arms=sys.argv[2].split(','); files=sys.argv[3:]
batches=['1073741824','','7','1']
for f in files:
    for arm in arms:
        shas=[]
        for b in batches:
            env=dict(os.environ)
            if b: env['NOME_CASCADE_BATCH']=b
            else: env.pop('NOME_CASCADE_BATCH',None)
            r=subprocess.run([d+'/driver-'+arm,'--stage=render','--base=https://example.org/d/',f],capture_output=True,env=env)
            shas.append(hashlib.sha256(r.stdout).hexdigest()[:12] if r.returncode==0 else 'rc%d'%r.returncode)
        print(os.path.basename(f), arm, ' '.join(shas), 'SAME' if len(set(shas))==1 else 'DIFF', flush=True)
