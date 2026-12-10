namespace Nome;
public sealed class Image {
    public int Width, Height;
    public string Kind="";
    public byte[] Bytes=new byte[0];
    internal Nome.Port.Cells Info=Nome.Port.NewCells();
}
