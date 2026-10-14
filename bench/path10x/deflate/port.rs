#[derive(Clone, Default)]
pub struct Cells { pub v: Vec<i32> }
impl Cells { pub fn new() -> Cells { Cells { v: Vec::new() } } }
pub fn cells_len(c: &Cells) -> i32 { c.v.len() as i32 }
pub fn cells_at(c: &Cells, i: i32) -> i32 { c.v[i as usize] }
pub fn cells_set(c: &mut Cells, i: i32, v: i32) { c.v[i as usize] = v; }
pub fn cells_push(c: &mut Cells, v: i32) -> i32 { c.v.push(v); (c.v.len() - 1) as i32 }
pub fn cells_drop(c: &mut Cells, n: i32) { c.v.truncate(n as usize); }
