import sys
# D1618/D1629's generated flat book: a page a chapter, every block a child of
# body, a running head and a chapter string on every page.
n = int(sys.argv[1])
o = ['<!doctype html><html><head><style>'
     '@page{size:A5;margin:20mm;@top-center{content:element(head)}@bottom-center{content:string(ch) " " counter(page)}}'
     '.head{position:running(head)}h2{break-before:page;string-set:ch content()}'
     'body{font:10pt/1.3 serif}</style></head><body><div class="head">The generated book</div>']
words = 'alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu'.split()
for i in range(n):
    o.append('<h2>Chapter %d</h2>' % i)
    for j in range(4):
        o.append('<p>' + ' '.join(words[(i + j + k) % 12] for k in range(40)) + '</p>')
o.append('</body></html>')
sys.stdout.write(''.join(o))
