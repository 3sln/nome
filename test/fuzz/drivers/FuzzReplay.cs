using System;using System.Text;
class FuzzReplay {
 static string LimitName(int k){var c=nome.Port.NewBytes();nome.Limits.LkName(k,c);var b=new StringBuilder();for(int i=0;i<nome.Port.BytesLen(c);i++)b.Append((char)nome.Port.BytesAt(c,i));return b.ToString();}
 static bool NamedLimit(string s){if(s==null)return false;for(int k=0;k<nome.Limits.LkCount();k++)if(s.StartsWith("the "+LimitName(k).Replace('-',' ')+" limit is ",StringComparison.Ordinal)&&s.Contains(". Raise it with NOME_LIMIT_",StringComparison.Ordinal))return true;return false;}
 static string Run(int kind,byte[] b){
  for(int k=0;k<nome.Limits.LkCount();k++)nome.Port.InstallLimit(k,nome.Fuzzprobe.FzLimit(k),true);
  if(nome.Fuzzprobe.FzRenders(kind)==1){
   var doc=nome.Port.NewBytes();nome.Fuzzprobe.FzDocument(kind,b,doc);
   var cfg=nome.Engine.NewConfig();for(int k=0;k<nome.Limits.LkCount();k++)cfg.Limit(LimitName(k),nome.Fuzzprobe.FzLimit(k));
   byte[] pdf=new nome.Engine(cfg).Render(Encoding.UTF8.GetString(nome.Port.BytesBlob(doc)),new nome.Medium(15360,15360,15360,0,0));
   var s=new StringBuilder("PDF ").Append(pdf.Length);foreach(byte v in pdf)s.Append(' ').Append(v);return s.ToString();
  }
  return nome.Fuzzprobe.FzProbe(kind,b).ToString(System.Globalization.CultureInfo.InvariantCulture);
 }
 static void Main(string[] args){int kind=int.Parse(args[0]);byte[] b=System.IO.File.ReadAllBytes(args[1]);try{Console.Write(Run(kind,b));}catch(Exception e){if(NamedLimit(e.Message))Console.Write("LIMIT "+e.Message);else throw;}}
}
