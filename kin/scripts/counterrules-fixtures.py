#!/usr/bin/env python3
"""Spec-derived counter-style scenes shared by engine and Chrome."""
from pathlib import Path
import json
out=Path(__file__).resolve().parents[2]/'test/acceptance/counterinput';cases=[]
def add(name,desc,value,rep,prefix='',suffix='. ',style='Sample',rules='',extra=''):
 css=rules+'@counter-style '+style+'{'+desc+'}'+extra+'p::before{content:counter(n,'+style+')}ol{list-style-type:'+style+'}'
 body='<p id=c style="counter-reset:n '+str(value)+'">End</p><ol start="'+str(value)+'"><li id=m>End</li></ol>'
 cases.append(dict(name=name,css=css,body=body,asks=['c:before','m:marker'],expected=[rep,prefix+rep+suffix],source='CounterStyles3 2,3.1-3.8'))
for value,rep in [(1,'A'),(2,'B'),(3,'C'),(4,'A'),(0,'C'),(-1,'B'),(-2147483648,'A')]:add('cyclic '+str(value),'system:cyclic;symbols:A B C;',value,rep)
for value,rep in [(0,'0'),(1,'1'),(2,'10'),(5,'101'),(-5,'-101'),(-2147483648,'-10000000000000000000000000000000')]:add('numeric '+str(value),'system:numeric;symbols:"0" "1";',value,rep)
for value,rep in [(1,'A'),(2,'B'),(3,'AA'),(6,'BB'),(7,'AAA'),(0,'0'),(-1,'-1')]:add('alphabetic '+str(value),'system:alphabetic;symbols:A B;',value,rep)
for value,rep in [(1,'*'),(2,'+'),(3,'**'),(4,'++'),(0,'0'),(-1,'-1')]:add('symbolic '+str(value),'system:symbolic;symbols:"*" "+";',value,rep)
for value,rep in [(0,'Z'),(1,'I'),(4,'IIII'),(6,'VI'),(14,'XIIII'),(-1,'-1')]:add('additive '+str(value),'system:additive;additive-symbols:10 X,5 V,1 I,0 Z;',value,rep)
for value,rep in [(2,'2'),(3,'Low'),(4,'Mid'),(5,'High'),(6,'6')]:add('fixed '+str(value),'system:fixed 3;symbols:Low Mid High;',value,rep)
add('fixed negative first','system:fixed -2;symbols:A B C;negative:"(" ")";',-1,'B')
add('fixed minimum first','system:fixed -2147483648;symbols:A B;',-2147483648,'A')
add('extends decimal','system:extends decimal;suffix:") ";',17,'17',suffix=') ')
add('extends custom descriptors','system:extends Base;suffix:"] ";',-3,'(0011)',prefix='[',suffix='] ',rules='@counter-style Base{system:numeric;symbols:"0" "1";negative:"(" ")";prefix:"[";pad:6 "0";}')
add('explicit negative alphabetic range','system:alphabetic;symbols:A B;range:-10 10;negative:"(" ")";',-3,'(AA)')
add('explicit negative symbolic range','system:symbolic;symbols:"*" "+";range:-10 10;negative:"(" ")";',-3,'(**)')
add('explicit negative additive range','system:additive;additive-symbols:5 V,1 I;range:-10 10;negative:"(" ")";',-6,'(VI)')
add('prefix suffix are marker only','system:numeric;symbols:"0" "1";prefix:"[";suffix:"] ";',5,'101',prefix='[',suffix='] ')
add('zero padding','system:extends decimal;pad:4 "0";',7,'0007')
add('negative padding counts both signs','system:extends decimal;pad:4 "0";negative:"(" ")";',-7,'(07)')
add('padding accepts symbol first','system:extends decimal;pad:"0" 4;',7,'0007')
add('padding repeats multi character symbols','system:extends decimal;pad:4 "ab";',7,'ababab7')
add('padding counts grapheme clusters','system:alphabetic;symbols:"a\u0301" B;pad:3 "0";',1,'00a\u0301')
add('empty numeric symbols still represent','system:numeric;symbols:"" "";',5,'')
add('empty symbolic huge value is finite work','system:symbolic;symbols:"";',2147483647,'')
add('empty negative and affixes','system:extends decimal;negative:"" "";prefix:"";suffix:"";',-5,'5',suffix='')
add('empty pad huge count is finite work','system:extends decimal;pad:2147483647 "";',1,'1')
add('range union accepts first','system:cyclic;symbols:A;range:-5 -3,2 4;fallback:upper-roman;',-4,'A')
add('range union accepts second','system:cyclic;symbols:A;range:-5 -3,2 4;fallback:upper-roman;',3,'A')
add('range falls back with original marker affixes','system:cyclic;symbols:A;range:1 2;fallback:upper-roman;prefix:"[";suffix:"] ";',4,'IV',prefix='[',suffix='] ')
add('infinite range includes negatives','system:symbolic;symbols:A;range:infinite infinite;',-2,'-AA')
add('missing fallback uses decimal','system:fixed;symbols:A;fallback:Missing;',2,'2')
add('missing extends uses decimal','system:extends Missing;suffix:": ";',12,'12',suffix=': ')
add('additive greedy failure falls back','system:additive;additive-symbols:3 A,2 B;fallback:upper-roman;',4,'IV')
add('additive no zero symbol falls back','system:additive;additive-symbols:1 I;',0,'0')
add('sixty characters supported','system:symbolic;symbols:A;',60,'A'*60)
add('huge representation falls back','system:symbolic;symbols:A;',2147483647,'2147483647')
add('last valid descriptor wins','system:cyclic;symbols:A;symbols:B;symbols:1;',1,'B')
add('invalid pad retains earlier value','system:extends decimal;pad:3 "0";pad:-1 "x";',2,'002')
add('invalid reversed range retains earlier','system:cyclic;symbols:A;range:1 1;range:5 2;fallback:upper-roman;',2,'II')
add('invalid additive ordering retains earlier','system:additive;additive-symbols:2 B,1 A;additive-symbols:1 X,2 Y;',3,'BA')
add('unrecognized descriptor ignored','system:cyclic;symbols:A;unknown:value;speak-as:spell-out;',1,'A')
add('explicit range auto resets inherited range','system:extends Base;range:auto;',3,'3',rules='@counter-style Base{system:extends decimal;range:1 1;fallback:upper-roman;}')
add('explicit empty suffix resets inherited','system:extends Base;suffix:"";',2,'2',suffix='',rules='@counter-style Base{system:extends decimal;suffix:") ";}')
add('explicit zero pad resets inherited','system:extends Base;pad:0 "x";',2,'2',rules='@counter-style Base{system:extends decimal;pad:4 "0";}')
add('extends cycle members use decimal independently','system:extends Other;prefix:"[";',2,'2',prefix='[',rules='@counter-style Other{system:extends Sample;pad:4 "0";}')
add('fallback cycle reaches decimal','system:fixed;symbols:A;fallback:Other;',3,'3',rules='@counter-style Other{system:fixed;symbols:B;fallback:Sample;}')
add('mutual fallback stops on representable value','system:fixed 1;symbols:A;fallback:Other;',2,'B',rules='@counter-style Other{system:fixed 2;symbols:B;fallback:Sample;}')
# Atomic replacement: later invalid definitions cannot hide an earlier valid rule.
add('invalid missing symbols rule has no effect','system:numeric;',1,'A',rules='@counter-style Sample{system:cyclic;symbols:A;}')
add('invalid numeric single symbol has no effect','system:numeric;symbols:B;',1,'A',rules='@counter-style Sample{system:cyclic;symbols:A;}')
add('invalid extends with symbols has no effect','system:extends decimal;symbols:B;',1,'A',rules='@counter-style Sample{system:cyclic;symbols:A;}')
add('later valid rule replaces whole descriptor set','system:cyclic;symbols:B;',1,'B',rules='@counter-style Sample{system:cyclic;symbols:A;prefix:"[";suffix:"] ";}')
add('custom names retain case','system:cyclic;symbols:A;',1,'A',style='Sample',rules='@counter-style sample{system:cyclic;symbols:B;}')
add('escaped custom name','system:cyclic;symbols:A;',1,'A',style='Sa\\6d ple')
add('predefined style may be overridden','system:cyclic;symbols:A;',4,'A',style='UPPER-ROMAN')
add('protected decimal cannot be overridden','system:cyclic;symbols:A;',4,'4',style='decimal')
add('protected disc cannot be overridden','system:cyclic;symbols:A;',4,'•',style='disc',suffix=' ')
add('inactive media does not override','system:cyclic;symbols:A;',1,'A',extra='@media screen{@counter-style Sample{system:cyclic;symbols:B;}}')
add('active media overrides','system:cyclic;symbols:A;',1,'B',extra='@media print{@counter-style Sample{system:cyclic;symbols:B;}}')
# Further composite cases authored separately from the simple formatter rows.
def composite(name,css,body,asks,expected):cases.append(dict(name=name,css=css,body=body,asks=asks,expected=expected,source='CounterStyles3 2,3; Lists3 8.1'))
body='<p id=c style="counter-reset:n 1">End</p><ol><li id=m>End</li></ol>'
use='p::before{content:counter(n,Sample)}ol{list-style-type:Sample}'
composite('layers choose later named layer','@layer a,b;@layer a{@counter-style Sample{system:cyclic;symbols:A}}@layer b{@counter-style Sample{system:cyclic;symbols:B}}'+use,body,['c:before','m:marker'],['B','B. '])
composite('unlayered name outranks later layered name','@counter-style Sample{system:cyclic;symbols:A}@layer b{@counter-style Sample{system:cyclic;symbols:B}}'+use,body,['c:before','m:marker'],['A','A. '])
composite('counters joins each formatted level','@counter-style Sample{system:alphabetic;symbols:A B}ol{counter-reset:n}li{counter-increment:n}li::before{content:counters(n,".",Sample)}','<ol><li id=outer>End<ol><li id=inner>End</li><li id=second>End</li></ol></li></ol>',['outer:before','inner:before','second:before'],['A','A.A','A.B'])
composite('invalid duplicate additive weights ignored','@counter-style Sample{system:additive;additive-symbols:2 B,1 A;additive-symbols:2 X,2 Y}'+use,body,['c:before','m:marker'],['A','A. '])
composite('none name cannot define a style','@counter-style none{system:cyclic;symbols:A}p::before{content:"[" counter(n,none) "]"}ol{list-style-type:none}',body,['c:before','m:marker'],['[]',''])
composite('tree scoped rules select own definitions','@counter-style Sample{system:cyclic;symbols:A}'+use,'<p id=outer style="counter-reset:n 1">End</p><div><template shadowrootmode=open><style>@counter-style Sample{system:cyclic;symbols:B}p::before{content:counter(n,Sample)}</style><p id=inner style="counter-reset:n 1">End</p></template></div>',['outer:before','inner:before'],['A','B'])

add('calculated fixed first integer','system:fixed calc(1 + 2);symbols:A B;',3,'A')
add('calculated padding integer','system:extends decimal;pad:calc(2 + 1) "0";',7,'007')
add('calculated range endpoints','system:cyclic;symbols:A;range:calc(1) calc(2);fallback:upper-roman;',3,'III')
add('calculated additive weights','system:additive;additive-symbols:calc(1 + 1) B,calc(1) A;',3,'BA')

add('negative calculated padding clamps at zero','system:extends decimal;pad:3 "0";pad:calc(-1) "0";',7,'7')
add('negative calculated weight clamps at zero','system:additive;additive-symbols:calc(-1) Z;',0,'Z')
add('calculated integer rounds half up','system:fixed calc(0.5);symbols:A B;',1,'A')
add('negative calculated integer rounds toward positive infinity','system:fixed calc(-1.5);symbols:A B;',-1,'A')

composite('inherited list style retains declaring tree', '@counter-style Sample{system:cyclic;symbols:A}#host{list-style-type:Sample}', '<div id=host><template shadowrootmode=open><style>@counter-style Sample{system:cyclic;symbols:B}</style><ol style="list-style-type:inherit"><li id=inner>End</li></ol></template></div>', ['inner:marker'], ['A. '])
composite('host list style binds shadow declaration tree', '@counter-style Sample{system:cyclic;symbols:A}', '<div id=host><template shadowrootmode=open><style>@counter-style Sample{system:cyclic;symbols:B}:host{display:list-item;list-style-type:Sample}</style>End</template></div>', ['host:marker'], ['B. '])

cases[51]['chrome_expected']=['2147483647','2147483647. ']
cases[51]['chrome_difference']='CounterStyles3 2 and 3.1.3 produce an empty representation regardless of repeat count; Chrome falls back for a large repetition count even with an empty symbol. The normative engine row retains the empty representation.'

# Extreme values come from CSS counter-set: HTML start's older billion-limit
# policy is a separate input conversion and is not part of Counter Styles3.
for case in cases:
 if case['name'] in ['cyclic -2147483648','numeric -2147483648','fixed minimum first','empty symbolic huge value is finite work','huge representation falls back']:
  value='-2147483648' if ('-2147483648' in case['name'] or case['name']=='fixed minimum first') else '2147483647'
  case['body']=case['body'].replace('<li id=m>','<li id=m style="counter-set:list-item '+value+'">')
  case['note']='CSS supplies the full I32 marker value independently of the older HTML start conversion limit.'

composite('predefined alias follows an author override', '@counter-style lower-alpha{system:cyclic;symbols:A}p::before{content:counter(n,lower-latin)}ol{list-style-type:lower-latin}', '<p id=c style="counter-reset:n 2">End</p><ol start=2><li id=m>End</li></ol>', ['c:before','m:marker'], ['A','A. '])
composite('predefined fallback follows an author override', '@counter-style cjk-decimal{system:cyclic;symbols:A}p::before{content:counter(n,upper-armenian)}ol{list-style-type:upper-armenian}', '<p id=c style="counter-reset:n 10000">End</p><ol start=10000><li id=m>End</li></ol>', ['c:before','m:marker'], ['A','A. '])
composite('custom extends follows an overridden predefined alias base', '@counter-style lower-alpha{system:cyclic;symbols:A}@counter-style Sample{system:extends lower-latin}p::before{content:counter(n,Sample)}ol{list-style-type:Sample}', '<p id=c style="counter-reset:n 2">End</p><ol start=2><li id=m>End</li></ol>', ['c:before','m:marker'], ['A','A. '])
composite('predefined alias cycle member independently extends decimal', '@counter-style lower-alpha{system:extends lower-latin;prefix:"["}p::before{content:counter(n,lower-latin)}ol{list-style-type:lower-latin}', '<p id=c style="counter-reset:n 2">End</p><ol start=2><li id=m>End</li></ol>', ['c:before','m:marker'], ['2','2. '])
composite('author member of predefined alias cycle retains only own descriptors', '@counter-style lower-alpha{system:extends lower-latin;prefix:"["}p::before{content:counter(n,lower-alpha)}ol{list-style-type:lower-alpha}', '<p id=c style="counter-reset:n 2">End</p><ol start=2><li id=m>End</li></ol>', ['c:before','m:marker'], ['2','[2. '])

# Normative predefined relationships are rules in Counter Styles3 6.2,
# so author overrides and extends cycles apply to them too. Chrome keeps
# these aliases bound to its built-in implementations; retain both results.
for index in [102,104,105,106]:
 cases[index]['chrome_expected']=['b','[b. ' if index==106 else 'b. ']
 cases[index]['chrome_difference']='CounterStyles3 6.2 defines lower-latin using system:extends lower-alpha; 3 and 3.1.7 apply named-rule overrides and all-member cycle handling. Chrome retains the built-in alphabetic alias. Normative engine strings remain independent.'
cases[103]['css']=cases[103]['css'].replace('upper-armenian','japanese-informal')
cases[103]['expected']=['A','A、']
cases[103]['source']='CounterStyles3 7.1.1: Japanese-informal range -9999..9999 and fallback:cjk-decimal; marker keeps the original U+3001 suffix.'

cases[103]['chrome_expected']=['一〇〇〇〇','一〇〇〇〇、']
cases[103]['chrome_difference']='CounterStyles3 7.1.1 defines fallback:cjk-decimal; 3 resolves the active named definition. Chrome keeps the built-in fallback implementation even when the name is overridden. Original Japanese marker affixes stay independent in both results.'
(out/'cases.json').write_text(json.dumps(cases,indent=2)+'\n')
print(len(cases),'authored counter-style scenes')
