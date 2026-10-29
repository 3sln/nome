import assert from 'node:assert/strict';
import {readFile,unlink,symlink} from 'node:fs/promises';
import {load,files,http} from '../../sdk/js/nome.mjs';
const nome=await load(process.env.NOME_STOCK_WASM);
const extensions=['.txt'],hosts=['127.0.0.1'];
const fileSnapshot=files(process.env.NOME_STOCK_ROOT,{extensions}),httpSnapshot=http({allowHosts:hosts});
extensions.push('.bin');hosts.push('other.test');assert.deepEqual(fileSnapshot.extensions,['.txt']);assert.deepEqual(httpSnapshot.allowHosts,['127.0.0.1']);
assert.equal(Object.isFrozen(fileSnapshot.extensions),true);assert.equal(Object.isFrozen(httpSnapshot.allowHosts),true);
let count=0;
for (const line of (await readFile(process.env.NOME_STOCK_CASES,'utf8')).trim().split('\n')) {
  const [mode,url,kind,len,messageField='']=line.split('\t');const message=messageField==='-'?'':messageField;const cfg=nome.config();
  if (mode==='none') {assert.equal(cfg._resolvers.size,0);count++;continue;}
  const isFile=mode==='files'||mode==='rootpin'||mode==='files-empty',root=process.env.NOME_STOCK_ROOT,factoryRoot=mode==='rootpin'?root+'-alias':root;
  if(mode==='rootpin'){await unlink(factoryRoot);await symlink(root,factoryRoot,'dir');}
  const scheme=isFile?'file':'http';
  const stock=isFile?files(mode==='files-empty'?'':factoryRoot,{extensions:['.txt']}):http({maxBytes:16,timeout:mode==='slow'?100:2000,maxRedirects:mode==='zero'?0:2,...(mode==='protected'?{}:{denyPrivateAddrs:false}),allowHosts:mode==='allow'?['127.0.0.1','localhost']:mode==='empty-host'?['']:[]});
  cfg.resolver(scheme,stock);const f=cfg._resolvers.get(scheme);
  if(mode==='rootpin'){assert.equal((await f('file://'+root+'/ok.txt')).kind,0);await unlink(factoryRoot);await symlink(root+'/../outside',factoryRoot,'dir');}
  const out=await f(url);
  assert.equal(out.kind,Number(kind),`${mode} ${url}: ${out.message}`);assert.equal(out.kind===0?out.bytes.length:-1,Number(len));assert.equal(out.message,message);if(out.kind!==0)assert.equal(out.bytes,undefined,"refusal contains bytes");
  let calls=0;cfg.resolver(scheme,async u=>{calls++;return f(u);});
  cfg.expander('x-stock',async ctx=>{const a=await ctx.resource(url);const b=await ctx.resource(url);assert.deepEqual(a,b);assert.equal(a?.length??-1,Number(len));return {};});
  const doc=await cfg.build().expand('<x-stock></x-stock>');assert.equal(calls,1,'final outcome cached');doc.drop();count++;
}
console.log(`  ok   JS ${count} stock policy scenarios; final outcomes cached`);

// Browser capability limits fail closed before fetch. No external I/O here.
const processObject=globalThis.process,fetchFunction=globalThis.fetch;
const protectedResolver=nome.config().resolver('https',http())._resolvers.get('https');
let fetches=0;
try {
 globalThis.process=undefined;globalThis.fetch=async()=>{fetches++;throw new Error('unexpected fetch');};
 const result=await protectedResolver('https://e.test/');assert.equal(result.kind,2);assert.equal(result.message,'resolver-address');assert.equal(fetches,0);
} finally {globalThis.process=processObject;globalThis.fetch=fetchFunction;}
console.log('  ok   browser address protection fails closed without DNS/pinning');

let exceptions=0;
const exceptionConfig=nome.config().resolver('throw',()=>{exceptions++;throw null;});
exceptionConfig.expander('x-throw',async ctx=>{assert.equal(await ctx.resource('throw:value'),null);assert.equal(await ctx.resource('throw:value'),null);return {};});
const exceptionDoc=await exceptionConfig.build().expand('<x-throw></x-throw>');assert.equal(exceptions,1);exceptionDoc.drop();
console.log('  ok   thrown non-Error values become final cached failures');
