namespace nome;
public sealed class Image {
    public int Width, Height;
    public string Kind="";
    public byte[] Bytes=new byte[0];
    public nome.Port.Cells Info=nome.Port.NewCells();
}
