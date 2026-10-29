mod nome;mod port;mod resources;
fn main(){
 let data=std::fs::read_to_string(std::env::var("NOME_STOCK_CASES").unwrap()).unwrap();let mut acc=Vec::new();
 for line in data.lines(){let row:Vec<_>=line.split('\t').collect();let mode=row[0];let mut r=resources::Resources::new("");
  if mode=="files" || mode=="rootpin" || mode=="files-empty" {
   let root=std::env::var("NOME_STOCK_ROOT").unwrap();let factory_root=if mode=="rootpin" {format!("{}-alias",root)}else if mode=="files-empty" {String::new()}else{root.clone()};
   if mode=="rootpin" {let _=std::fs::remove_file(&factory_root);std::os::unix::fs::symlink(&root,&factory_root).unwrap();}
   r.resolver("file",resources::files(&factory_root,&[".txt"]));
   if mode=="rootpin" {assert_eq!(r.get(&format!("file://{}/ok.txt",root)).kind(),0);std::fs::remove_file(&factory_root).unwrap();std::os::unix::fs::symlink(std::path::Path::new(&root).parent().unwrap().join("outside"),&factory_root).unwrap();}
  }
  else if mode!="none" {let mut opts=resources::HttpOptions::default();opts.max_bytes=16;opts.timeout=if mode=="slow" {100}else{2000};opts.max_redirects=if mode=="zero" {0}else{2};if mode!="protected" {opts.deny_private_addrs=false;}
   if mode=="empty-host" {opts.allow_hosts=vec![String::new()];}
   if mode=="allow" {opts.allow_hosts=vec!["127.0.0.1".into(),"localhost".into()];}r.resolver("http",resources::http(opts));}
  let o=r.get(row[1]);let again=r.get(row[1]);assert_eq!(o.kind(),again.kind());
  let message=match &o {resources::Outcome::Denied(m)|resources::Outcome::Failed(m)=>m.as_str(),_=>""};
  if let resources::Outcome::Found(b)=&o {if let resources::Outcome::Found(b2)=again {assert_eq!(*b,b2);}else{panic!("cache changed");}}
  acc.push(format!("{}:{}:{}:{}",o.kind(),o.len(),message,r.calls));
 }
 // A missing transport executable is a failed resolver, never an absent URL.
 let original_path=std::env::var_os("PATH");std::env::set_var("PATH","");
 let mut options=resources::HttpOptions::default();options.deny_private_addrs=false;options.timeout=2000;
 let mut missing=resources::Resources::new("");missing.resolver("http",resources::http(options));
 let reference=std::env::var("NOME_STOCK_BASE").unwrap()+"/ok";
 match missing.get(&reference) {resources::Outcome::Failed(message)=>assert_eq!(message,"resolver-io"),other=>panic!("missing curl must fail, got {}",other.kind())}
 assert_eq!(missing.get(&reference).kind(),3);assert_eq!(missing.calls,1);
 if let Some(path)=original_path {std::env::set_var("PATH",path);}else{std::env::remove_var("PATH");}
 println!("{}",acc.join(" "));
}
