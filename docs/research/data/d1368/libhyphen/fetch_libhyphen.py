import json, subprocess, sys
from pathlib import Path
D = Path(__file__).resolve().parents[5] / '.cache/hreg2/libhyphen'
D.mkdir(parents=True, exist_ok=True)
def get(url, dst):
    if dst.exists(): return dst.read_bytes()
    subprocess.run(['curl', '--disable', '-sSf', '--proto', '=https', '--max-redirs', '0', '-o', str(dst), url], check=True)
    return dst.read_bytes()
c = json.loads(get('https://api.github.com/repos/hunspell/hyphen/commits/master', D / 'commit.json'))
sha = c['sha']
print(sha, c['commit']['committer']['date'])
for f in ['hyphen.c', 'hyphen.h', 'hnjalloc.c', 'hnjalloc.h', 'example.c', 'README.nonstandard', 'README.compound', 'COPYING', 'substrings.pl', 'README.hyphen']:
    get(f'https://raw.githubusercontent.com/hunspell/hyphen/{sha}/{f}', D / f)
print('ok')
