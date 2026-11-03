import java.nio.file.*;
public class FuzzReplay {
 static String limitName(int k) {var c=nome.Port.newBytes();nome.Limits.lkName(k,c);var b=new StringBuilder();for(int i=0;i<nome.Port.bytesLen(c);i++)b.append((char)nome.Port.bytesAt(c,i));return b.toString();}
 static boolean namedLimit(String s) {if(s==null)return false;for(int k=0;k<nome.Limits.lkCount();k++)if(s.startsWith("the "+limitName(k).replace('-',' ')+" limit is ")&&s.contains(". Raise it with NOME_LIMIT_"))return true;return false;}
 static String run(int kind,byte[] b) {
  for(int k=0;k<nome.Limits.lkCount();k++)nome.Port.installLimit(k,nome.Fuzzprobe.fzLimit(k),true);
  if(nome.Fuzzprobe.fzRenders(kind)==1) {
   var doc=nome.Port.newBytes();nome.Fuzzprobe.fzDocument(kind,b,doc);
   var cfg=nome.Engine.newConfig();for(int k=0;k<nome.Limits.lkCount();k++)cfg.limit(limitName(k),nome.Fuzzprobe.fzLimit(k));
   byte[] pdf=new nome.Engine(cfg).render(new String(nome.Port.bytesBlob(doc),java.nio.charset.StandardCharsets.UTF_8),new nome.Medium(15360,15360,15360,0,0));
   var s=new StringBuilder("PDF ").append(pdf.length);for(byte v:pdf)s.append(' ').append(v&255);return s.toString();
  }
  return Integer.toString(nome.Fuzzprobe.fzProbe(kind,b));
 }
 public static void main(String[] args) throws Exception {
  int kind=Integer.parseInt(args[0]);byte[] b=Files.readAllBytes(Path.of(args[1]));
  try {System.out.print(run(kind,b));}catch(RuntimeException e){if(namedLimit(e.getMessage()))System.out.print("LIMIT "+e.getMessage());else throw e;}
 }
}
