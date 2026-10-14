// The SAME algorithm as kin's nome.deflate (greedy, hash chain depth 32, fixed
// Huffman or stored per 65535-byte block, zlib wrapper) written the way a Rust
// programmer would: bytes not i32 cells, usize indices, a u64 bit buffer, tables,
// state reused across calls. Must produce byte-identical output.
const WIN: usize = 32768; const DEPTH: usize = 32; const BLOCK: usize = 65535;
pub struct Hand { head: Vec<i32>, prev: Vec<i32>, toks: Vec<(u16,u16)>, out: Vec<u8>, acc: u64, n: u32 }
#[inline] fn hash(a:u8,b:u8,c:u8)->usize { ((((a as usize)*32 + b as usize)*32) + c as usize) & 32767 }
#[inline] fn lit_len(s:u32)->u32 { if s<144 {8} else if s<256 {9} else if s<280 {7} else {8} }
#[inline] fn lit_code(s:u32)->u32 { if s<144 {48+s} else if s<256 {400+(s-144)} else if s<280 {s-256} else {192+(s-280)} }
fn base(code:u32)->u32 { let i=code-257; if i<8 {return 3+i} if i==28 {return 258} let g=(i-8)/4; let w=(i-8)%4; (11+((1u32<<(g+2))-4)*2)+w*(1<<(g+1)) }
fn extra(code:u32)->u32 { let i=code-257; if i<8||i==28 {0} else {1+(i-8)/4} }
fn dbase(c:u32)->u32 { if c<4 {return c+1} let g=(c-2)/2; (1+(1u32<<g)*2)+(c%2)*(1<<g) }
fn dextra(c:u32)->u32 { if c<4 {0} else {(c-2)/2} }
fn log2(x:u32)->u32 { 31 - x.leading_zeros() }
fn len_code(run:u32)->u32 { if run<11 { return if run<3 {257} else {254+run} } if run>=258 {return 285} let x=run-3; let g=log2(x)-3; 265+4*g+((x-(1<<(g+3)))>>(g+1)) }
fn dist_code(b:u32)->u32 { if b<5 { return if b<1 {0} else {b-1} } if b>24576 {return 29} let x=b-1; let g=log2(x); 2*g+((x>>(g-1))&1) }
impl Hand {
  pub fn new()->Hand { Hand{head:vec![-1;32768],prev:vec![-1;WIN],toks:Vec::new(),out:Vec::new(),acc:0,n:0} }
  #[inline] fn bits(&mut self, v:u32, n:u32) { self.acc |= ((v as u64) & ((1u64<<n)-1)) << self.n; self.n += n; while self.n>=8 { self.out.push(self.acc as u8); self.acc>>=8; self.n-=8; } }
  #[inline] fn code(&mut self, c:u32, n:u32) { let r = c.reverse_bits() >> (32-n); self.bits(r,n) }
  fn flush(&mut self) { if self.n>0 { self.out.push(self.acc as u8); self.acc=0; self.n=0; } }
  fn tokens(&mut self, s:&[u8], from:usize, stop:usize) {
    self.toks.clear(); let mut at=from;
    while at<stop {
      let (mut bl, mut bd) = (0usize, 0usize);
      if at+2 <= stop-1 {
        let h=hash(s[at],s[at+1],s[at+2]); let mut cand=self.head[h];
        for _ in 0..DEPTH {
          if cand<0 {break} let c=cand as usize; if at<=c || at-c>WIN {break}
          let ask = bl==0 || (at+bl<stop && s[c+bl]==s[at+bl]);
          if ask { let lim=(stop-at).min(258); let mut n=0; while n<lim && s[c+n]==s[at+n] {n+=1}
            if n>=3 && n>bl { bl=n; bd=at-c; } }
          cand=self.prev[c%WIN];
        }
      }
      if bl>=3 { self.toks.push((bl as u16, bd as u16)); for k in 0..bl { self.insert(s,at+k,stop) } at+=bl; }
      else { self.toks.push((s[at] as u16, 0)); self.insert(s,at,stop); at+=1; }
    }
  }
  #[inline] fn insert(&mut self, s:&[u8], at:usize, stop:usize) { if at+2>stop-1 {return} let h=hash(s[at],s[at+1],s[at+2]); self.prev[at%WIN]=self.head[h]; self.head[h]=at as i32; }
  fn cost(&self)->u64 { let mut b=3u64; for &(a,d) in &self.toks { if d==0 { b+=lit_len(a as u32) as u64 } else { let lc=len_code(a as u32); let dc=dist_code(d as u32); b+=(lit_len(lc)+extra(lc)+5+dextra(dc)) as u64 } } b+lit_len(256) as u64 }
  pub fn zlib(&mut self, s:&[u8]) -> Vec<u8> {
    self.out.clear(); self.acc=0; self.n=0; self.head.fill(-1); self.prev.fill(-1);
    self.out.push(120); self.out.push(156);
    let n=s.len();
    if n==0 { self.bits(1,1); self.bits(1,2); self.code(lit_code(256),lit_len(256)); self.flush(); }
    let mut from=0;
    while from<n { let stop=(from+BLOCK).min(n); let last=(stop>=n) as u32; self.tokens(s,from,stop);
      let fixed=self.cost(); let plain=((stop-from)*8+47) as u64;
      if fixed<=plain { self.bits(last,1); self.bits(1,2); let toks=std::mem::take(&mut self.toks);
        for &(a,d) in &toks { if d==0 { let b=a as u32; self.code(lit_code(b),lit_len(b)) } else { let run=a as u32; let back=d as u32; let lc=len_code(run); let dc=dist_code(back);
          self.code(lit_code(lc),lit_len(lc)); self.bits(run-base(lc),extra(lc)); self.code(dc,5); self.bits(back-dbase(dc),dextra(dc)); } }
        self.toks=toks; self.code(lit_code(256),lit_len(256));
      } else { self.bits(last,1); self.bits(0,2); self.flush(); let m=(stop-from) as u32; self.bits(m%256,8); self.bits(m/256,8); self.bits(255-m%256,8); self.bits(255-m/256,8); self.out.extend_from_slice(&s[from..stop]); }
      from=stop; }
    self.flush();
    let (mut a, mut b) = (1u32, 0u32); for ch in s.chunks(3800) { for &x in ch { a+=x as u32; b+=a; } a%=65521; b%=65521; }
    self.out.extend_from_slice(&[(b>>8) as u8, b as u8, (a>>8) as u8, a as u8]);
    std::mem::take(&mut self.out)
  }
}
