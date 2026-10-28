#!/usr/bin/env python3
"""Locale boundaries must reject three compiling mutations, then restore."""
from pathlib import Path
import argparse, gzip, json, shutil, subprocess
p=argparse.ArgumentParser();p.add_argument('--output',type=Path,required=True);args=p.parse_args()
args.output.mkdir(parents=True,exist_ok=True)
mutants=[
 ('java-default-output','kin/scripts/identity','        System.setOut(new java.io.PrintStream(new java.io.FileOutputStream(java.io.FileDescriptor.out), true, java.nio.charset.StandardCharsets.UTF_8));','        // Mutant: inherited stdout encoding.'),
 ('csharp-default-number-output','host/csharp/Nome/Port.cs',"s.Append(v.ToString(System.Globalization.CultureInfo.InvariantCulture)).Append(' ');","s.Append(v).Append(' ');"),
 ('csharp-default-number-input','host/csharp/Nome/Port.cs','int.TryParse(f, System.Globalization.NumberStyles.Integer, System.Globalization.CultureInfo.InvariantCulture, out v)','int.TryParse(f, out v)'),
]
lock=Path('.mutation-lock');lock.open('x').close()
original={Path(m[1]):Path(m[1]).read_bytes() for m in mutants}
results=[]
try:
 for name,source,old,new in mutants:
  path=Path(source);s=original[path].decode('utf-8');assert s.count(old)==1,name
  assert shutil.disk_usage('.').free>=10*1024**3,'STOP disk floor'
  try:
   path.write_text(s.replace(old,new),encoding='utf-8')
   print('FOREGROUND',name,flush=True)
   run=subprocess.run(['kin/scripts/cap','900','bb','identity'],stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
   (args.output/(name+'.txt.gz')).write_bytes(gzip.compress(run.stdout,mtime=0))
   log=run.stdout.decode('utf-8',errors='replace')
   assert run.returncode==1 and 'Abort trap' not in log and 'Unhandled exception' not in log and ('FAIL go and java answer different trees' in log or 'FAIL locale invariant' in log), (name,run.returncode,log[-2500:])
   results.append(dict(name=name,exit=run.returncode,compiling_red=True))
   (args.output/'mutations.json').write_text(json.dumps(results,indent=2)+'\n',encoding='utf-8')
   print('ASSERTION RED',name,flush=True)
  finally:path.write_bytes(original[path])
finally:
 for path,data in original.items():path.write_bytes(data)
 lock.unlink()
subprocess.run(['kin/scripts/emit'],check=True,stdout=subprocess.DEVNULL)
