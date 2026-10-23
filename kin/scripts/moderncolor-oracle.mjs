// Independent CSSWG sample arithmetic; no nome runtime imports.
import fs from 'node:fs';
import vm from 'node:vm';
import {fileURLToPath} from 'node:url';
import {resolve} from 'node:path';
const source=fs.readFileSync(new URL('../../test/acceptance/moderncolorinput/conversions.js',import.meta.url),'utf8');
const ctx={multiplyMatrices:(m,v)=>m.map(row=>row.reduce((s,c,i)=>s+c*v[i],0))};vm.createContext(ctx);vm.runInContext(source,ctx);
function xyz(space,c){switch(space){
 case 'srgb':return ctx.lin_sRGB_to_XYZ(ctx.lin_sRGB(c));
 case 'srgb-linear':return ctx.lin_sRGB_to_XYZ(c);
 case 'display-p3':return ctx.lin_P3_to_XYZ(ctx.lin_P3(c));
 case 'display-p3-linear':return ctx.lin_P3_to_XYZ(c);
 case 'a98-rgb':return ctx.lin_a98rgb_to_XYZ(ctx.lin_a98rgb(c));
 case 'rec2020':return ctx.lin_2020_to_XYZ(ctx.lin_2020(c));
 case 'prophoto-rgb':return ctx.D50_to_D65(ctx.lin_ProPhoto_to_XYZ(ctx.lin_ProPhoto(c)));
 case 'xyz-d50':return ctx.D50_to_D65(c);
 case 'xyz-d65':return c;
 case 'lab':return ctx.D50_to_D65(ctx.Lab_to_XYZ(c));
 case 'lch':return ctx.D50_to_D65(ctx.Lab_to_XYZ(ctx.LCH_to_Lab(c)));
 case 'oklab':return ctx.OKLab_to_XYZ(c);
 case 'oklch':return ctx.OKLab_to_XYZ(ctx.OKLCH_to_OKLab(c));
 case 'hsl': {const [h,s,l]=c,a=s/100*Math.min(l/100,1-l/100);const f=n=>{const k=(n+h/30)%12;return l/100-a*Math.max(-1,Math.min(k-3,9-k,1));};return xyz('srgb',[f(0),f(8),f(4)]);}
 case 'hwb': {const [h,w,b]=c;if(w+b>=100)return xyz('srgb',[w/(w+b),w/(w+b),w/(w+b)]);const pure=toRGB(xyz('hsl',[h,100,50]));return xyz('srgb',pure.map(x=>x*(1-w/100-b/100)+w/100));}
 default:throw new Error(space);
}}
const toRGB=x=>ctx.gam_sRGB(ctx.XYZ_to_lin_sRGB(x));
const fromRGB=x=>ctx.XYZ_to_OKLab(ctx.lin_sRGB_to_XYZ(ctx.lin_sRGB(x)));
const inGamut=x=>x.every(v=>v>=-1e-7&&v<=1+1e-7);
const clip=x=>x.map(v=>Math.max(0,Math.min(1,v)));
function map(space,c){const origin=xyz(space,c),lab=space==='oklab'?c:space==='oklch'?ctx.OKLCH_to_OKLab(c):ctx.XYZ_to_OKLab(origin),rgb=space==='srgb'?c:toRGB(origin);if(lab[0]>=1)return [1,1,1];if(lab[0]<=0)return [0,0,0];if(inGamut(rgb))return clip(rgb);
 const delta=(rgb,lab)=>Math.hypot(...fromRGB(rgb).map((v,i)=>v-lab[i]));let clipped=clip(rgb);if(delta(clipped,lab)<.02)return clipped;
 const chroma=Math.hypot(lab[1],lab[2]);let min=0,max=chroma,minIn=true;
 while(max-min>.0001){const mid=(min+max)/2;const current=[lab[0],lab[1]*mid/chroma,lab[2]*mid/chroma];const candidate=toRGB(ctx.OKLab_to_XYZ(current));if(minIn&&inGamut(candidate)){min=mid;continue;}clipped=clip(candidate);const E=delta(clipped,current);if(E<.02){if(.02-E<.0001)return clipped;minIn=false;min=mid;}else max=mid;}
 return clipped;
}
const cases=[
 ['lab(50% 0 0)','lab',[50,0,0]],['lch(60% 40 30)','lch',[60,40,30]],['oklab(.6 .1 -.05)','oklab',[.6,.1,-.05]],['oklch(.65 .15 40)','oklch',[.65,.15,40]],
 ...['srgb','srgb-linear','display-p3','display-p3-linear','a98-rgb','prophoto-rgb','rec2020','xyz-d50','xyz-d65'].map(space=>[`color(${space} .2 .4 .6)`,space,[.2,.4,.6]]),
 ['color-mix(in srgb,red,blue)','srgb',[.5,0,.5]],
 ['color(display-p3 1 0 0)','display-p3',[1,0,0]],['color(display-p3 0 1 0)','display-p3',[0,1,0]],['color(display-p3 1 1 0)','display-p3',[1,1,0]],
 ['color(srgb 1.3 .2 -.1)','srgb',[1.3,.2,-.1]],['oklch(.76 .27 60)','oklch',[.76,.27,60]],['oklab(1 .2 .1)','oklab',[1,.2,.1]],['oklab(0 .2 .1)','oklab',[0,.2,.1]],
];
const mr=fromRGB([1,0,0]),mb=fromRGB([0,0,1]);
cases.push(['color-mix(in oklab,red,blue)','oklab',mr.map((v,i)=>(v+mb[i])/2)]);
cases.push(['color(srgb .2 .4 .6 / .25)','srgb',[.2,.4,.6],.25]);
cases.push(['color-mix(in srgb,red 20%,blue 20%)','srgb',[.5,0,.5],.4]);
const result=cases.map(([css,space,components,alpha=1])=>{const mapped=map(space,components);return {css,space,components,alpha,mapped,rgb:mapped.map(v=>Math.round(v*255))}});
export {map,xyz};
if (resolve(process.argv[1] ?? '')===fileURLToPath(import.meta.url)) console.log(JSON.stringify(result,null,2));
