#!/usr/bin/env python3
"""Host aliases for emon's idempotent registry publishers. No implicit build."""
from pathlib import Path
import hashlib,json,subprocess,sys
from package import ROOT,version
ALIASES={'rust':'crates','js':'npm','fonts':'npm','java':'maven','csharp':'nuget','dart':'pub'}
def main():
    args=sys.argv[1:]
    if args and args[0] in ['c','pod','cli']:
        assert args[1:]==['--dry-run'],'archive attachment is a separate reviewed release-ops operation'
        dist=ROOT/'dist';v=version();manifest=json.loads((dist/'artifacts.json').read_text())
        for name in manifest[args[0]]:
            p=dist/name;assert v in p.name and p.is_file()
            print(hashlib.sha256(p.read_bytes()).hexdigest(),name)
        print('outcome=dry-run; no archive attached');return
    if args:args[0]=ALIASES.get(args[0],args[0])
    raise SystemExit(subprocess.run(['bb','-cp','tools','-f','tools/release/publish.clj',*args],cwd=ROOT).returncode)
if __name__=='__main__':main()
