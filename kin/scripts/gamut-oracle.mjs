// Quantize the source first; compare integer runtime arithmetic to independent doubles.
import {map} from './moderncolor-oracle.mjs';
const one=16777216, rows=[];
const tags={'srgb':0,'srgb-linear':1,'display-p3':2,'a98-rgb':3,'prophoto-rgb':4,'rec2020':5,'xyz-d50':6,'xyz-d65':7,'lab':8,'lch':9,'oklab':10,'oklch':11,'display-p3-linear':12,'hsl':13,'hwb':14};
function add(space,c){const scale=space==='lab'?[100,100,100]:space==='lch'?[100,100,360]:space==='oklch'?[1,1,360]:['hsl','hwb'].includes(space)?[360,100,100]:[1,1,1];
 const input=c.map((v,i)=>Math.round(v/scale[i]*one)),actual=input.map((v,i)=>v/one*scale[i]);
 const expected=map(space,actual);if(!expected.every(v=>Number.isFinite(v)&&v>=0&&v<=1))throw new Error('invalid numeric oracle');
 rows.push({space:tags[space],name:space,input,expected});
}
for(const space of ['srgb','srgb-linear','display-p3','display-p3-linear','a98-rgb','prophoto-rgb','rec2020','xyz-d50','xyz-d65']){
 for(const a of [-.5,0,.25,.75,1.5])for(const b of [-.5,0,.25,.75,1.5])for(const c of [-.5,0,.25,.75,1.5])add(space,[a,b,c]);
}
for(const space of ['lab','oklab'])for(const l of [0,.1,.5,.9,1])for(const a of [-.5,-.1,0,.1,.5])for(const b of [-.5,-.1,0,.1,.5])add(space,space==='lab'?[l*100,a*100,b*100]:[l,a,b]);
for(const space of ['lch','oklch'])for(const l of [0,.1,.5,.9,1])for(const c of [0,.1,.3,.5])for(const h of [0,30,90,180,270,330])add(space,space==='lch'?[l*100,c*100,h]:[l,c,h]);
for(const space of ['hsl','hwb'])for(const h of [0,60,120,180,240,300])for(const a of [0,25,75,100])for(const b of [0,25,75,100])add(space,[h,a,b]);
console.log(JSON.stringify(rows));
