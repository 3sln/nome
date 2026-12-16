import sys
words = ('alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu '
         'nu xi omicron pi rho sigma tau upsilon phi chi psi omega').split()
for name, atomic in (('final-plain', False), ('final-atomic', True)):
    rows = []
    for i in range(400):
        text = ' '.join(words[(i * 5 + k) % len(words)] for k in range(6 + i % 11))
        if atomic:
            text = '<span style="display: inline-block">%s</span>' % text
        rows.append('<tr><td>%d</td><td>%s</td><td>%d.%02d</td></tr>' % (i, text, i * 37 % 1000, i % 100))
    with open('%s/%s.html' % (sys.argv[1], name), 'w') as f:
        f.write('<!doctype html><style>@page { size: 260px 200px; margin: 16px; } '
                '@page ledger { @top-center { content: counter(page); } } '
                'body { font: 10px/1.3 sans-serif } table { page: ledger; border-collapse: collapse } '
                'td { border: 1px solid #888 }</style>'
                '<h1>Ledger</h1><table>%s</table>' % ''.join(rows))
