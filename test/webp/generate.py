#!/usr/bin/env python3
"""Explicit WebP vector regeneration; never called by a gate. Encoder: libwebp 1.6.0."""
from pathlib import Path
import struct,zlib,subprocess,shutil,json,hashlib
import argparse, tempfile, ctypes.util
parser=argparse.ArgumentParser(description=__doc__)
parser.add_argument('--go-image',type=Path,required=True,help='golang.org/x/image v0.18.0 source directory')
args=parser.parse_args()
root=Path(__file__).resolve().parent;source=args.go_image.resolve()/'testdata'
assert '1.6.0' in subprocess.check_output(['cwebp','-version']).decode(), 'fixture encoder is pinned to libwebp 1.6.0'

for p in source.glob('*.webp'):
 if p.name.startswith('video'):continue
 name=('lossless-ref-' if '.lossless.' in p.name else 'lossy-ref-')+p.name
 shutil.copyfile(p,root/name)
def png(w,h,fn):
 p=bytearray()
 for y in range(h):
  p.append(0)
  for x in range(w):p.extend(fn(x,y))
 def chunk(t,p):return struct.pack('>I',len(p))+t+p+struct.pack('>I',zlib.crc32(t+p))
 return b'\x89PNG\r\n\x1a\n'+chunk(b'IHDR',struct.pack('>IIBBBBB',w,h,8,6,0,0,0))+chunk(b'IDAT',zlib.compress(p))+chunk(b'IEND',b'')
patterns={
 'solid':(1,1,lambda x,y:(13,71,201,255)),
 'palette2':(67,19,lambda x,y:(255,0,37,255) if (x+y)%3 else (0,91,191,51)),
 'palette4':(65,19,lambda x,y:((x%2)*255,(y%2)*255,70,255)),
 'palette16':(69,21,lambda x,y:((x%4)*64,(y%4)*64,128,255)),
 'palette256':(73,39,lambda x,y:((x%16)*16,(y%16)*16,128,255)),
 'gradient':(117,79,lambda x,y:((x*2)%256,(y*3)%256,(x+y)%256,(x*3+y*2)%256)),
 'repeats':(129,81,lambda x,y:((x%7)*29,(y%5)*37,((x+y)%9)*21,255)),
 'opaque':(49,37,lambda x,y:((x*x+y*13)%256,(y*y+x*17)%256,(x*7+y*31)%256,255)),
}
for name,(w,h,fn) in patterns.items():
 p=root/(name+'.png');p.write_bytes(png(w,h,fn))
 for method in (0,6):
  subprocess.run(['cwebp','-quiet','-lossless','-exact','-m',str(method),str(p),'-o',str(root/f'lossless-{name}-m{method}.webp')],check=True)
 for quality in (0,80,100):
  subprocess.run(['cwebp','-quiet','-q',str(quality),'-m','6',str(p),'-o',str(root/f'lossy-{name}-q{quality}.webp')],check=True)
 if name!='opaque':p.unlink()

rgba=root/'rgba.png';rgba.write_bytes(png(17,11,lambda x,y:((x*31+y*17)%256,(y*37+x*3)%256,(x*x*13+y*9)%256,(x*23+y*47)%256)))
for name,flags in [('lossless',['-lossless','-exact']),('lossless-fast',['-lossless','-exact','-m','0']),('lossy',['-q','75'])]:
 subprocess.run(['cwebp','-quiet',*flags,str(rgba),'-o',str(root/(name+'.webp'))],check=True)

scratch=tempfile.TemporaryDirectory(prefix='nome-webp-fixtures-')
import ctypes as C
def chunks(b):
 p=12
 while p+8<=len(b):
  n=struct.unpack_from('<I',b,p+4)[0];yield b[p:p+4],b[p+8:p+8+n];p+=8+n+(n&1)
def chunk(t,b):return t+struct.pack('<I',len(b))+b+(b'\0' if len(b)&1 else b'')
def riff(ch):b=b'WEBP'+b''.join(ch);return b'RIFF'+struct.pack('<I',len(b))+b
vp8=dict(chunks((root/'lossy-opaque-q80.webp').read_bytes()))[b'VP8 ']
w,h=49,37
alpha=[(x*17+y*31)%256 for y in range(h) for x in range(w)]
header=bytes([16,0,0,0])+(w-1).to_bytes(3,'little')+(h-1).to_bytes(3,'little')
for f in range(4):
 res=[]
 for y in range(h):
  for x in range(w):
   i=y*w+x;pred=0
   if f:
    if y==0:pred=alpha[i-1] if x else 0
    elif x==0:pred=alpha[i-w]
    elif f==1:pred=alpha[i-1]
    elif f==2:pred=alpha[i-w]
    else:pred=max(0,min(255,alpha[i-1]+alpha[i-w]-alpha[i-w-1]))
   res.append((alpha[i]-pred)%256)
 for compressed in range(2):
  payload=bytes(res)
  if compressed:
   raw=b''.join(b'\0'+b''.join(bytes((0,res[y*w+x],0,255)) for x in range(w)) for y in range(h))
   def pc(t,p):return struct.pack('>I',len(p))+t+p+struct.pack('>I',zlib.crc32(t+p))
   png=b'\x89PNG\r\n\x1a\n'+pc(b'IHDR',struct.pack('>IIBBBBB',w,h,8,6,0,0,0))+pc(b'IDAT',zlib.compress(raw))+pc(b'IEND',b'')
   inp=Path(scratch.name)/'alpha.png';inp.write_bytes(png)
   out=Path(scratch.name)/'alpha.webp'
   subprocess.run(['cwebp','-quiet','-lossless','-exact',str(inp),'-o',str(out)],check=True)
   payload=dict(chunks(out.read_bytes()))[b'VP8L'][5:]
  b=riff([chunk(b'VP8X',header),chunk(b'ALPH',bytes([compressed+4*f])+payload),chunk(b'VP8 ',vp8)])
  (root/f'lossy-alpha-filter{f}-c{compressed}.webp').write_bytes(b)

payload=chunk(b'VP8L',dict(chunks((root/'lossless.webp').read_bytes()))[b'VP8L'])
last=chunk(b'VP8L',dict(chunks((root/'lossless-solid-m0.webp').read_bytes()))[b'VP8L'])
for offset in (False,True):
 for blend in (0,2):
  w,h=(23,19) if offset else (17,11);x,y=(2,4) if offset else (0,0)
  vp8x=bytes([18,0,0,0])+(w-1).to_bytes(3,'little')+(h-1).to_bytes(3,'little')
  def frame(x,y,w,h,flags,data):return chunk(b'ANMF',(x//2).to_bytes(3,'little')+(y//2).to_bytes(3,'little')+(w-1).to_bytes(3,'little')+(h-1).to_bytes(3,'little')+(60000).to_bytes(3,'little')+bytes([flags])+data)
  b=riff([chunk(b'VP8X',vp8x),chunk(b'ANIM',bytes([72,48,24,128,0,0])),frame(x,y,17,11,blend,payload),frame(0,0,1,1,2,last)])
  name=f'animated-{"offset" if offset else "full"}-blend{blend}.webp';(root/name).write_bytes(b)
lib=C.CDLL(ctypes.util.find_library('webpdemux') or '/opt/homebrew/lib/libwebpdemux.dylib')
class Data(C.Structure):_fields_=[('bytes',C.POINTER(C.c_uint8)),('size',C.c_size_t)]
lib.WebPAnimDecoderNewInternal.argtypes=[C.POINTER(Data),C.c_void_p,C.c_int];lib.WebPAnimDecoderNewInternal.restype=C.c_void_p
lib.WebPAnimDecoderGetNext.argtypes=[C.c_void_p,C.POINTER(C.POINTER(C.c_uint8)),C.POINTER(C.c_int)];lib.WebPAnimDecoderGetNext.restype=C.c_int
lib.WebPAnimDecoderDelete.argtypes=[C.c_void_p]
for p in root.glob('animated-*.webp'):
 b=p.read_bytes();buf=(C.c_uint8*len(b)).from_buffer_copy(b);d=Data(buf,len(b));dec=lib.WebPAnimDecoderNewInternal(C.byref(d),None,0x0107);assert dec,p
 pix=C.POINTER(C.c_uint8)();stamp=C.c_int();assert lib.WebPAnimDecoderGetNext(dec,C.byref(pix),C.byref(stamp))
 vx=dict(chunks(b))[b'VP8X'];w=int.from_bytes(vx[4:7],'little')+1;h=int.from_bytes(vx[7:10],'little')+1
 p.with_suffix('.rgba').write_bytes(C.string_at(pix,4*w*h));lib.WebPAnimDecoderDelete(dec)
manifest={p.name:hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(list(root.glob('*.webp'))+list(root.glob('*.rgba')))}
(root/'sha256.json').write_text(json.dumps(manifest,indent=2)+'\n')

scratch.cleanup()
