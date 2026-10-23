// Explicit SVG oracle normalization for Chrome's low-resolution PDF pattern
// rasterization. Browser getBBox/DOMMatrix supply independent geometry. Only
// the authored, bounded supplement subset is admitted; no nome code is used.
import {writeFileSync} from 'node:fs';
const [endpoint,url,output,specJSON]=process.argv.slice(2);
const spec=JSON.parse(specJSON), origin=new URL(url).origin;
if(!/^http:\/\/127\.0\.0\.1:\d+$/.test(origin))throw Error('isolated fixture origin required');
const timer=setTimeout(()=>{console.error('pattern oracle timeout');process.exit(1)},60000);
const info=await(await fetch(`${endpoint}/json/new?about:blank`,{method:'PUT'})).json();
const ws=new WebSocket(info.webSocketDebuggerUrl);await new Promise((r,j)=>{ws.onopen=r;ws.onerror=j});
let next=0;const pending=new Map();
function call(method,params={}){return new Promise((r,j)=>{let id=++next;pending.set(id,{r,j});ws.send(JSON.stringify({id,method,params}))})}
ws.addEventListener('message',event=>{const m=JSON.parse(event.data),p=pending.get(m.id);if(p){pending.delete(m.id);m.error?p.j(Error(JSON.stringify(m.error))):p.r(m.result)}
 if(m.method==='Fetch.requestPaused'){let q=m.params,u=new URL(q.request.url),ok=u.origin===origin||u.protocol==='data:';call(ok?'Fetch.continueRequest':'Fetch.failRequest',ok?{requestId:q.requestId}:{requestId:q.requestId,errorReason:'BlockedByClient'}).catch(e=>{throw e})}});
function normalize(){
 const ns='http://www.w3.org/2000/svg';let serial=0,cells=0;
 const make=(tag,attrs={})=>{const el=document.createElementNS(ns,tag);for(let [k,v]of Object.entries(attrs))el.setAttribute(k,String(v));return el};
 const id=()=>`nome-pattern-oracle-${serial++}`;
 const matrix=(a)=>new DOMMatrix([a.a,a.b,a.c,a.d,a.e,a.f]);
 const textMatrix=(m)=>`matrix(${m.a} ${m.b} ${m.c} ${m.d} ${m.e} ${m.f})`;
 const transform=(raw)=>{let el=make('g',{transform:raw||''}),c=el.transform.baseVal.consolidate();return c?matrix(c.matrix):new DOMMatrix()};
 const copy=(el)=>{let e=el.cloneNode(true);e.removeAttribute('id');return e};
 function paint(target,property,depth){
  if(depth>8)throw Error('bounded oracle nesting');
  const style=getComputedStyle(target),value=style.getPropertyValue(property),match=value.match(/#([^)'"\s]+)/);
  if(!match)return;
  const pattern=document.getElementById(decodeURIComponent(match[1]));if(pattern?.localName!=='pattern')return;
  if(property!=='fill')throw Error('oracle subset: pattern fills');
  const chain=[];let current=pattern;
  while(current){if(chain.includes(current)||chain.length===64)throw Error('template cycle');chain.push(current);
   const href=current.hasAttribute('href')?current.getAttribute('href'):current.getAttributeNS('http://www.w3.org/1999/xlink','href');
   current=href?.startsWith('#')?document.getElementById(href.slice(1)):null;if(current&&current.localName!=='pattern')throw Error('pattern template type')}
  const attr=(name,fallback)=>chain.find(e=>e.hasAttribute(name))?.getAttribute(name)??fallback;
  const source=chain.find(e=>[...e.children].some(c=>!['title','desc'].includes(c.localName)));if(!source)return;
  const box=target.getBBox();if(box.width<=0||box.height<=0)throw Error('nondegenerate oracle box');
  const svg=target.ownerSVGElement,view=svg.viewBox.baseVal;
  const vw=view.width||svg.width.baseVal.value,vh=view.height||svg.height.baseVal.value;
  const object=attr('patternUnits','objectBoundingBox')!=='userSpaceOnUse';
  const length=(raw,basis)=>raw.endsWith('%')?parseFloat(raw)*basis/100:parseFloat(raw);
  const x=length(attr('x','0'),object?1:vw),y=length(attr('y','0'),object?1:vh);
  const w=length(attr('width','0'),object?1:vw),h=length(attr('height','0'),object?1:vh);if(!(w>0&&h>0))throw Error('positive oracle tile');
  const B=object?new DOMMatrix([box.width,0,0,box.height,box.x,box.y]):new DOMMatrix();
  const BT=transform(attr('patternTransform','')).multiply(B),inverse=BT.inverse();
  const corners=[[box.x,box.y],[box.x+box.width,box.y],[box.x,box.y+box.height],[box.x+box.width,box.y+box.height]].map(([x,y])=>new DOMPoint(x,y).matrixTransform(inverse));
  const i0=Math.floor((Math.min(...corners.map(p=>p.x))-x)/w)-1,i1=Math.ceil((Math.max(...corners.map(p=>p.x))-x)/w)+1;
  const j0=Math.floor((Math.min(...corners.map(p=>p.y))-y)/h)-1,j1=Math.ceil((Math.max(...corners.map(p=>p.y))-y)/h)+1;
  if((i1-i0)*(j1-j0)>4096)throw Error('oracle tile bound');
  const defs=make('defs'),prototype=make('g',{id:id()}),ps=getComputedStyle(pattern);
  for(let p of ['fill','stroke','color','fill-rule','font-family','font-size','stroke-width'])prototype.style.setProperty(p,ps.getPropertyValue(p));
  for(let child of source.children)if(!['title','desc'].includes(child.localName))prototype.append(copy(child));
  defs.append(prototype);svg.append(defs);expand(prototype,depth+1);
  const clipping=make('clipPath',{id:id(),clipPathUnits:'userSpaceOnUse'}),outline=copy(target);
  outline.removeAttribute('transform');outline.style.cssText='fill:black;stroke:none;opacity:1;fill-opacity:1;marker:none';outline.setAttribute('clip-rule',style.fillRule);clipping.append(outline);defs.append(clipping);
  const wrapper=make('g'),layer=make('g',{'clip-path':`url(#${clipping.id})`});
  if(target.hasAttribute('transform'))wrapper.setAttribute('transform',target.getAttribute('transform'));
  wrapper.append(layer);target.before(wrapper);target.removeAttribute('transform');target.style.setProperty('fill','none');wrapper.append(target);
  let content=new DOMMatrix();const vb=attr('viewBox','').trim();
  if(vb){if(object)throw Error('oracle subset: user-space viewBox');
   let [vx,vy,bw,bh]=vb.split(/[ ,]+/).map(Number),aspect=attr('preserveAspectRatio','xMidYMid meet').split(/\s+/);
   let sx=w/bw,sy=h/bh,dx=0,dy=0;
   if(aspect[0]!=='none'){sx=sy=aspect[1]==='slice'?Math.max(sx,sy):Math.min(sx,sy);dx=(w-bw*sx)*(aspect[0].includes('xMax')?1:aspect[0].includes('xMid')?.5:0);dy=(h-bh*sy)*(aspect[0].includes('YMax')?1:aspect[0].includes('YMid')?.5:0)}
   content=new DOMMatrix([sx,0,0,sy,dx-vx*sx,dy-vy*sy]);
  }else{const C=attr('patternContentUnits','userSpaceOnUse')==='objectBoundingBox'?new DOMMatrix([box.width,0,0,box.height,0,0]):new DOMMatrix();const linear=new DOMMatrix([B.a,0,0,B.d,0,0]);content=linear.inverse().multiply(C)}
  for(let j=j0;j<j1;j++)for(let i=i0;i<i1;i++){
   let clip=make('clipPath',{id:id(),clipPathUnits:'userSpaceOnUse'});clip.append(make('rect',{x:x+i*w,y:y+j*h,width:w,height:h,transform:textMatrix(BT)}));defs.append(clip);
   let cell=make('g',{'clip-path':`url(#${clip.id})`}),M=BT.translate(i*w+x,j*h+y).multiply(content);
   cell.append(make('use',{href:'#'+prototype.id,transform:textMatrix(M)}));layer.append(cell);cells++;
  }
 }
 function expand(root,depth){for(let el of [...root.querySelectorAll('path,rect,circle,ellipse,polygon,polyline,line,text')]){
  if(root===document&&el.closest('defs,pattern,marker,clipPath,mask'))continue;
  if(!el.isConnected)continue;paint(el,'fill',depth);paint(el,'stroke',depth);
 }}
 expand(document,0);return {html:'<!doctype html>\n'+document.documentElement.outerHTML+'\n',cells};
}
try{
 await call('Page.enable');await call('Network.enable');await call('Fetch.enable',{patterns:[{urlPattern:'*'}]});
 await call('Emulation.setEmulatedMedia',{media:'print'});await call('Emulation.setTimezoneOverride',{timezoneId:'UTC'});await call('Emulation.setLocaleOverride',{locale:'en-US'});
 const loaded=new Promise(r=>{const f=e=>{if(JSON.parse(e.data).method==='Page.loadEventFired'){ws.removeEventListener('message',f);r()}};ws.addEventListener('message',f)});
 await call('Page.navigate',{url});await loaded;
 const ready=await call('Runtime.evaluate',{awaitPromise:true,returnByValue:true,expression:'(async()=>{await document.fonts.ready;await Promise.all([...document.images].map(i=>i.decode()));return document.readyState})()'});if(ready.result.value!=='complete')throw Error('fixture not ready');
 const clip={x:0,y:0,width:spec.width,height:spec.height,scale:3};
 const before=(await call('Page.captureScreenshot',{format:'png',clip,captureBeyondViewport:true})).data;
 const result=await call('Runtime.evaluate',{returnByValue:true,expression:`(${normalize.toString()})()`});if(result.exceptionDetails)throw Error(JSON.stringify(result.exceptionDetails));
 const after=(await call('Page.captureScreenshot',{format:'png',clip,captureBeyondViewport:true})).data;
 if(process.env.NOME_PATTERN_ORACLE_DIAGNOSTIC){writeFileSync(process.env.NOME_PATTERN_ORACLE_DIAGNOSTIC+'-before.png',Buffer.from(before,'base64'));writeFileSync(process.env.NOME_PATTERN_ORACLE_DIAGNOSTIC+'-after.png',Buffer.from(after,'base64'))}
 const comparison=await call('Runtime.evaluate',{awaitPromise:true,returnByValue:true,expression:`(async()=>{const data=${JSON.stringify([before,after])};let pixels=[];for(let raw of data){let img=new Image();img.src='data:image/png;base64,'+raw;await img.decode();let c=document.createElement('canvas');c.width=img.width;c.height=img.height;let g=c.getContext('2d');g.drawImage(img,0,0);pixels.push(g.getImageData(0,0,c.width,c.height).data)}return ${JSON.stringify(spec.regions)}.map(r=>{let sum=0,n=0;for(let y=r.y*3;y<(r.y+r.height)*3;y++)for(let x=r.x*3;x<(r.x+r.width)*3;x++)for(let k=0;k<3;k++){let p=(y*${spec.width*3}+x)*4+k;sum+=Math.abs(pixels[0][p]-pixels[1][p]);n++}return {id:r.id,mae:sum/(n*255)}})})()`});
 if(comparison.exceptionDetails)throw Error(JSON.stringify(comparison.exceptionDetails));
 console.log(JSON.stringify({cells:result.result.value.cells,screen:comparison.result.value}));
 if(comparison.result.value.some(r=>r.mae>.012))throw Error('normalization changes live SVG pixels '+JSON.stringify(comparison.result.value));
 writeFileSync(output,result.result.value.html);
}finally{try{await(await fetch(`${endpoint}/json/close/${encodeURIComponent(info.id)}`)).text()}finally{ws.close();clearTimeout(timer)}}
