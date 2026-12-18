import java.io.*;
import java.net.*;
import java.util.Arrays;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;

public class RelayInput {
 static long sample() throws Exception {
  try(Socket s=new Socket("127.0.0.1",38746)){
   s.setTcpNoDelay(true);
   s.setSoTimeout(5000);
   DataInputStream in=new DataInputStream(s.getInputStream());
   OutputStream out=s.getOutputStream();
   byte[] greeting=new byte[49];
   in.readFully(greeting);
   out.write(greeting,17,32);
   out.write(new byte[]{12,0,0,(byte)220,31,10,1,0,0,1});
   if(in.read()!=1)throw new IOException("session");
   int count=0; boolean marked=false;
   long start=0;
   while(true){
    int kind;
    try{kind=in.read();}
    catch(SocketTimeoutException e){
     if(start==0||s.getSoTimeout()!=560)throw e;
     out.write(new byte[5]);
     s.setSoTimeout(5000);
     continue;
    }
    if(kind<0)throw new EOFException();
    int size=(in.readUnsignedByte()<<16)|in.readUnsignedShort();
    byte[] data=new byte[size];
    in.readFully(data);
    if(kind==14){if(size!=2||data[0]!=0||data[1]!=42)throw new IOException("token");marked=true;continue;}
    if(kind==0){out.write(new byte[5]);continue;}
    if(kind!=8)continue;
    Bitmap b=BitmapFactory.decodeByteArray(data,4,size-4);
    if(b==null)throw new IOException("decode");
    int pixel=b.getPixel(0,0);
    b.recycle();
    if(++count==4){
     start=System.nanoTime();
     out.write(new byte[]{2,0,0,0,0,(byte)131,0,0,0,0,0,42});
     s.setSoTimeout(560);
    }else if(count==5){
     if(!marked||pixel!=0xff020000)throw new IOException("stale response");
     return (System.nanoTime()-start)/1000;
    }
   }
  }
 }
 static void editor()throws Exception{
  try(Socket s=new Socket("127.0.0.1",38746)){
   s.setSoTimeout(10000);
   DataInputStream in=new DataInputStream(s.getInputStream());
   for(int pass=0;pass<5;pass++){
    int y=0,total=0;
    long start=System.nanoTime(),first=0,last=0,cpu=0;
    s.getOutputStream().write(1);
    while(y<1080){
     int header=in.readInt(),size=header&0xffffff;
     int kind=header>>>24;
     byte[] data=new byte[size];
     in.readFully(data);
     last=System.nanoTime();
     if(y==0)first=last;
     total+=size+4;
     if(kind==13){
      kind=data[0];
      ByteArrayInputStream compressed=new ByteArrayInputStream(data,4,data.length-4);
      byte[] raw=new byte[((data[1]&255)<<16)|((data[2]&255)<<8)|(data[3]&255)];
      try(DataInputStream z=new DataInputStream(new java.util.zip.InflaterInputStream(compressed))){z.readFully(raw);}
      data=raw;
     }
     if(kind!=12||((data[0]&255)*256+(data[1]&255))!=y)throw new IOException("band order");
     Bitmap b=BitmapFactory.decodeByteArray(data,2,data.length-2);
     if(b==null||b.getWidth()!=1920)throw new IOException("invalid strip");
     y+=b.getHeight();
     b.recycle();
     cpu+=System.nanoTime()-last;
    }
    if(y!=1080)throw new IOException("height");
    System.out.println("Editor ADB 4Mbps+140ms bytes="+total+" first="+(first-start)/1000000+" received="+(last-start)/1000000+" ready="+(System.nanoTime()-start)/1000000+" decode="+cpu/1000000);
   }
  }
 }
 public static void main(String[] args)throws Exception{
  long[] times=new long[20];
  for(int i=0;i<times.length;i++)times[i]=sample();
  editor();
  Arrays.sort(times);
  if(times[10]>=500000)throw new AssertionError("input waiting for video credit");
  System.out.println("ADB synthetic click-to-decode us, delayed credit 560ms median="+(times[9]+times[10])/2+" p95="+times[18]);
 }
}
