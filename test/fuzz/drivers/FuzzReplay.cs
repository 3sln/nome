using System;using System.Text;
class FuzzReplay {
 static string LimitName(int k){var c=Nome.Port.NewBytes();Nome.Limits.LkName(k,c);var b=new StringBuilder();for(int i=0;i<Nome.Port.BytesLen(c);i++)b.Append((char)Nome.Port.BytesAt(c,i));return b.ToString();}
 static bool NamedLimit(string s){if(s==null)return false;for(int k=0;k<Nome.Limits.LkCount();k++)if(s.StartsWith("the "+LimitName(k).Replace('-',' ')+" limit is ",StringComparison.Ordinal)&&s.Contains(". Raise it with NOME_LIMIT_",StringComparison.Ordinal))return true;return false;}
 static string Run(int kind,byte[] b){
  for(int k=0;k<Nome.Limits.LkCount();k++)Nome.Port.InstallLimit(k,Nome.Fuzzprobe.FzLimit(k),true);
  if(Nome.Fuzzprobe.FzRenders(kind)==1){
   var doc=Nome.Port.NewBytes();Nome.Fuzzprobe.FzDocument(kind,b,doc);
   var cfg=Nome.Engine.NewConfig();for(int k=0;k<Nome.Limits.LkCount();k++)cfg.Limit(LimitName(k),Nome.Fuzzprobe.FzLimit(k));
   byte[] pdf=new Nome.Engine(cfg).Render(Encoding.UTF8.GetString(Nome.Port.BytesBlob(doc)),new Nome.Medium(15360,15360,15360,0,0));
   var s=new StringBuilder("PDF ").Append(pdf.Length);foreach(byte v in pdf)s.Append(' ').Append(v);return s.ToString();
  }
  return Nome.Fuzzprobe.FzProbe(kind,b).ToString(System.Globalization.CultureInfo.InvariantCulture);
 }
 static void Main(string[] args){int kind=int.Parse(args[0]);byte[] b=System.IO.File.ReadAllBytes(args[1]);try{Console.Write(Run(kind,b));}catch(Exception e){if(NamedLimit(e.Message))Console.Write("LIMIT "+e.Message);else throw;}}
}
