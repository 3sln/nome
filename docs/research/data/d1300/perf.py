import subprocess, os, sys, statistics, tempfile, pathlib
repo=pathlib.Path('/Users/raystubbs/Projects/@3sln/nome'); SP=pathlib.Path(sys.argv[1]); rounds=int(sys.argv[2])
w=pathlib.Path(tempfile.mkdtemp(dir=SP))
small=[]
for i in range(60):
    p=w/f's{i}.html'; p.write_bytes(subprocess.run(['python3',repo/'bench/path10x/smalldoc.py',str(i)],capture_output=True,check=True).stdout); small.append(p)
books={}
for n in (12,48):
    p=w/f'b{n}.html'; p.write_bytes(subprocess.run(['python3',repo/'kin/scripts/benchbook.py',str(n)],capture_output=True,check=True).stdout); books[n]=p
def cpu(binary, path):
    pid=os.spawnv(os.P_NOWAIT, str(binary), [str(binary),'--stage=render','--base=https://example.org/d/','--root='+str(repo/'test'),str(path)]) if False else None
    p=subprocess.Popen([str(binary),'--stage=render','--base=https://example.org/d/','--root='+str(repo/'test'),str(path)],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
    _,status,ru=os.wait4(p.pid,0); assert status==0
    return ru.ru_utime+ru.ru_stime
res={}
for r in range(rounds):
    print('round',r,os.getloadavg(),flush=True)
    for host in ('go','rust'):
        for arm in ('before','after'):
            b=SP/f'drv-{arm}'/f'driver-{host}'
            res.setdefault((host,'small60',arm),[]).append(sum(cpu(b,p) for p in small))
            for n,p in books.items(): res.setdefault((host,f'book{n}',arm),[]).append(cpu(b,p))
for host in ('go','rust'):
    for wl in ('small60','book12','book48'):
        b=res[(host,wl,'before')]; a=res[(host,wl,'after')]
        print(f'{host} {wl}: before min {min(b):.2f} med {statistics.median(b):.2f}  after min {min(a):.2f} med {statistics.median(a):.2f}  ratio(med) {statistics.median(a)/statistics.median(b):.3f}')
