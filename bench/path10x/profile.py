#!/usr/bin/env python3
"""Named kin-function timers in a throwaway generated Go build (D1084).

profile.py <frozen-drivers> <documents-dir> <resolver-root> <count>
Uses smalldocsgo.go's complete API sequence. Timers accumulate process CPU
(user+system) and monotonic wall time, inclusive, outermost recursive call
only. Instrumentation changes no production source. Compare uninstrumented
binaries for performance claims; these timers locate work, with overhead.
"""
from pathlib import Path
import os
import re
import shutil
import subprocess
import sys
import tempfile

REPO = Path(__file__).resolve().parents[2]
FUNCTIONS = {
    'tablepaint': ['TpPaintInputs', 'TpPlacementIndex', 'tpOrder', 'tpClips', 'TpPageModel',
                   'tpPageModel', 'tpLines', 'tpXLines', 'tpPageEdges'],
    'tableedges': ['TeBuild', 'TeBuildObjects', 'TeObjects', 'TeIndex', 'TeGridIndex', 'TeObjectList'],
    'tablelayout': ['TlPrepare', 'TlWidths', 'tlOneWidth'],
    'tablegrid': ['TgBuild'],
    'emitloop': ['EpTablePaintInputs', 'EpTaggedPaintInputs'],
    'textpass': ['TpTextPassInc'],
    'round': ['RdBreak'],
    'blocklayout': ['BlLayout'],
    'dlbuild': ['DbIndex'],
}

TIMERS = '''package port
import("fmt";"os";"sort";"syscall";"time")
type profRow struct{depth,n int; cpu,wall float64}
var prof=map[string]*profRow{}
func profCPU()float64{var r syscall.Rusage; syscall.Getrusage(syscall.RUSAGE_SELF,&r);return float64(r.Utime.Sec+r.Stime.Sec)+float64(r.Utime.Usec+r.Stime.Usec)*1e-6}
func ProfileStart(name string)func(){r:=prof[name];if r==nil{r=&profRow{};prof[name]=r};r.depth++;if r.depth>1{return func(){r.depth--}};a:=profCPU();t:=time.Now();return func(){r.cpu+=profCPU()-a;r.wall+=time.Since(t).Seconds();r.n++;r.depth--}}
func ProfileDump(){keys:=[]string{};for k:=range prof{keys=append(keys,k)};sort.Strings(keys);for _,k:=range keys{r:=prof[k];fmt.Fprintf(os.Stderr,"PROFILE %s calls=%d cpu=%.6f wall=%.6f\\n",k,r.n,r.cpu,r.wall)}}
'''


def main():
    drivers, docs, root = [Path(p).resolve() for p in sys.argv[1:4]]
    count = int(sys.argv[4])
    if shutil.disk_usage(REPO).free < 10 * 1024**3:
        raise RuntimeError('Disk below 10 GiB; stop')
    with tempfile.TemporaryDirectory(prefix='nome-profile-') as scratch:
        work = Path(scratch)
        shutil.copytree(drivers/'build/go', work/'go')
        source = (REPO/'bench/path10x/smalldocsgo.go').read_text()
        source = source.replace('"fmt"', '"fmt"\n "nome/port"')
        source = source.replace('func main() {', 'func main() {\n defer port.ProfileDump()')
        (work/'go/main.go').write_text(source)
        for module, names in FUNCTIONS.items():
            path = work/'go'/module/(module+'.go')

            def insert(match):
                name = match[1]
                if name in names:
                    return match[0]+'\n defer port.ProfileStart("'+module+'.'+name+'")()'
                return match[0]

            path.write_text(re.sub(r'func (\w+)\([^\n]*\) [^\n]*\{', insert, path.read_text()))
        (work/'go/port/profile.go').write_text(TIMERS)
        env = dict(os.environ, GOCACHE=str(REPO/'.cache/go-build'), GOFLAGS='-trimpath')
        subprocess.run(['go', 'build', '-o', str(work/'profile'), '.'], cwd=work/'go', env=env, check=True)
        subprocess.run([work/'profile', docs, root, str(count)], env=env, check=True)


if __name__ == '__main__':
    main()
