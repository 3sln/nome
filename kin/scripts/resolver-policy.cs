using nome;
var acc=new System.Collections.Generic.List<string>();
foreach(string line in System.IO.File.ReadAllLines(System.Environment.GetEnvironmentVariable("NOME_STOCK_CASES")!)) {
 var row=line.Split('\t');var mode=row[0];var r=new Resources("");
 if(mode=="files"||mode=="rootpin"||mode=="files-empty") {
  var root=System.Environment.GetEnvironmentVariable("NOME_STOCK_ROOT")!;var factoryRoot=mode=="rootpin"?root+"-alias":root;
  if(mode=="rootpin"){if(System.IO.Directory.Exists(factoryRoot))System.IO.Directory.Delete(factoryRoot);System.IO.Directory.CreateSymbolicLink(factoryRoot,root);}
  r.Resolver("file",Resources.Files(mode=="files-empty"?"":factoryRoot,new[]{".txt"}));
  if(mode=="rootpin"){if(r.Get("file://"+root+"/ok.txt").Kind!=0)throw new System.Exception("prime root");System.IO.Directory.Delete(factoryRoot);System.IO.Directory.CreateSymbolicLink(factoryRoot,System.IO.Path.Combine(System.IO.Path.GetDirectoryName(root)!,"outside"));}
 }
 else if(mode!="none") {var opts=new Resources.HttpOptions{MaxBytes=16,Timeout=mode=="slow"?100:2000,MaxRedirects=mode=="zero"?0:2};
  if(mode!="protected")opts.DenyPrivateAddrs=false;
  if(mode=="empty-host")opts.AllowHosts=new[]{""};
  if(mode=="allow")opts.AllowHosts=new[]{"127.0.0.1","localhost"};r.Resolver("http",Resources.Http(opts));}
 var o=r.Get(row[1]);if(o.Kind!=0&&o.Bytes!=null)throw new System.Exception("refusal contains bytes");var again=r.Get(row[1]);if(o.Kind!=again.Kind || !(o.Bytes??System.Array.Empty<byte>()).SequenceEqual(again.Bytes??System.Array.Empty<byte>()))throw new System.Exception("cache changed");
 acc.Add($"{o.Kind}:{o.Length()}:{(o.Kind==4?"":o.Message)}:{r.Calls}");
}System.Console.WriteLine(string.Join(" ",acc));
