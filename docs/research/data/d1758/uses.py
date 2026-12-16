import re, sys
R = '/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-ae00c34952e6085fe/'
L = open(R + 'kin/projloop.kin').read().split('\n')
start = next(i for i, l in enumerate(L) if '(defn ^I32 pj-run [' in l)
def find(pat, nth=0, frm=start):
    k = 0
    for i in range(frm, len(L)):
        if pat in L[i]:
            if k == nth: return i
            k += 1
s = find('(cells-drop placed 0)')
m = find('(fpd-frame-view geo pframes pview)', 1)
e = find('(defn ', 0, start + 1) - 1
names = sys.argv[1:]
for n in names:
    rx = re.compile(r'[\s(\[]' + re.escape(n) + r'[\s)\]]')
    a = [i + 1 for i in range(s, e + 1) if rx.search(L[i]) and not L[i].strip().startswith('(comment')]
    b = [i for i in a if i - 1 >= m]
    print('%-20s postloop %-40s postmg %s' % (n, a[:8], b[:8]))
print('loop-end', s + 1, 'mg', m + 1, 'end', e + 1)
