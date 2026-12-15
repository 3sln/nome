import sys, random, os
os.chdir(os.path.dirname(os.path.abspath(__file__)))
random.seed(7)
words = "the quick brown fox jumps over lazy dog pack my box with five dozen liquor jugs sphinx of black quartz judge vow".split()
def para(n):
    return ' '.join(random.choice(words) for _ in range(n)).capitalize() + '.'
# text-heavy: about four A4 pages of 11pt paragraphs
paras = ''.join(f'<p>{para(90)}</p>' for _ in range(28))
open('text.html','w').write(f'<!doctype html><html><head><meta charset="utf-8"><style>@page{{size:A4;margin:2cm}}body{{font:11pt/1.4 sans-serif}}h1{{font-size:20pt}}</style></head><body><h1>Text heavy</h1>{paras}</body></html>')
# 240 filtered cards
kinds = ['filter:blur(2px)', 'filter:drop-shadow(2px 3px 4px rgba(0,0,0,.5))', 'filter:blur(1px) grayscale(1)', 'backdrop-filter:blur(3px)']
cards = ''.join(f'<div class="c" style="{kinds[i%4]}"><b>Card {i}</b><br>{para(12)}</div>' for i in range(240))
open('cards.html','w').write(f'<!doctype html><html><head><meta charset="utf-8"><style>@page{{size:A4;margin:1cm}}body{{font:9pt sans-serif;background:linear-gradient(90deg,#fde,#def)}}.c{{display:inline-block;width:4.2cm;height:2.6cm;margin:4px;padding:6px;border-radius:8px;border:1px solid #446;background:rgba(255,255,255,.6);vertical-align:top;overflow:hidden}}</style></head><body>{cards}</body></html>')
