package com._3sln.nome;
import com._3sln.nome.Resources;
public class Main {public static void main(String[] args)throws Exception {
 var acc=new java.util.ArrayList<String>();
 for(String line:java.nio.file.Files.readAllLines(java.nio.file.Path.of(System.getenv("NOME_STOCK_CASES")))) {
  var row=line.split("\t",-1);var mode=row[0];var r=new Resources("");
  if(mode.equals("files")||mode.equals("rootpin")||mode.equals("files-empty")) {
   var root=java.nio.file.Path.of(System.getenv("NOME_STOCK_ROOT"));var factoryRoot=mode.equals("rootpin")?java.nio.file.Path.of(root+"-alias"):root;
   if(mode.equals("rootpin")){java.nio.file.Files.deleteIfExists(factoryRoot);java.nio.file.Files.createSymbolicLink(factoryRoot,root);}
   r.resolver("file",Resources.files(mode.equals("files-empty")?"":factoryRoot.toString(),new String[]{".txt"}));
   if(mode.equals("rootpin")){if(r.get("file://"+root+"/ok.txt").kind!=0)throw new AssertionError("prime root");java.nio.file.Files.delete(factoryRoot);java.nio.file.Files.createSymbolicLink(factoryRoot,root.getParent().resolve("outside"));}
  }
  else if(!mode.equals("none")) {var opts=new Resources.HttpOptions();opts.maxBytes=16;opts.timeout=mode.equals("slow")?100:2000;opts.maxRedirects=mode.equals("zero")?0:2;if(!mode.equals("protected"))opts.denyPrivateAddrs=false;
   if(mode.equals("empty-host"))opts.allowHosts=new String[]{""};
   if(mode.equals("allow"))opts.allowHosts=new String[]{"127.0.0.1","localhost"};r.resolver("http",Resources.http(opts));}
  var o=r.get(row[1]);if(o.kind!=0&&o.bytes!=null)throw new AssertionError("refusal contains bytes");var again=r.get(row[1]);if(o.kind!=again.kind||!java.util.Arrays.equals(o.bytes,again.bytes))throw new AssertionError("cache changed");
  acc.add(o.kind+":"+o.length()+":"+(o.kind==4?"":o.message)+":"+r.calls);
 }System.out.println(String.join(" ",acc));}}
