#!/usr/bin/env python3
"""D1165 assertion mutations; exclusive lock, foreground gates, finally restore."""
from pathlib import Path
import json, os, shutil, subprocess, tempfile
ROOT=Path(__file__).resolve().parents[2];os.chdir(ROOT)
mutants=[
 ('room-spent-twice','kin/leader.kin','^:mut ^I32 room gap','^:mut ^I32 room (+ gap gap)',['unit','go'],'--- FAIL: TestDifferentPatternsShareTheSameAvailableGap'),
 ('float-band-handoff','kin/textpass.kin','avail indent flts lh) 1)','avail indent (new-cells) lh) 1)',['engine','leader-bands','-v'],'leader-bands: left float'),
 ('whole-copy-minimum','kin/leader.kin','(if (> minimum floor-share)','(if (< minimum (- floor-share floor-share))',['unit','go'],'--- FAIL: TestLongPatternMinimumIsFrozenBeforeEqualSharing'),
 ('end-anchoring','kin/leaderlayout.kin','(set pad (ld-start share width))','(set pad 0)',['engine','leaders:','-v'],'leaders: two share one gap'),
]
lock=ROOT/'.mutation-lock';lock.mkdir();backups={p:Path(p).read_bytes() for _,p,*_ in mutants};rows=[]
try:
 with tempfile.TemporaryDirectory(prefix='nome-leader-mutations-') as tmp:
  for name,path,before,after,gate,needle in mutants:
   if shutil.disk_usage(ROOT).free<10*1024**3:raise RuntimeError('STOP below10GiB')
   source=backups[path].decode();assert source.count(before)==1,name;Path(path).write_text(source.replace(before,after))
   try:
    log=Path(tmp)/(name+'.txt')
    with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb',*gate],stdout=f,stderr=subprocess.STDOUT)
    text=log.read_text();assert r.returncode and needle in text,(name,text[-4000:])
    assert not any(x in text for x in ('could not compile','undefined:','error CS','syntax error','----- Error','panic:','panicked at')),name+' failed before assertions'
    rows.append(dict(name=name,gate=gate,exit=r.returncode,compiled_assertion_red=True,tail=text[-3000:]));print(name,'compiled assertion RED',flush=True)
   finally:Path(path).write_bytes(backups[path])
finally:
 for path,data in backups.items():Path(path).write_bytes(data)
 lock.rmdir()
 subprocess.run(['kin/scripts/emit'],check=True,stdout=subprocess.DEVNULL)
 Path('docs/research/data/d1165/mutations.json').write_text(json.dumps(rows,indent=2)+'\n')
assert len(rows)==len(mutants)
