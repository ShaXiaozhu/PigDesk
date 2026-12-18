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
 public static void main(String[] args)throws Exception{
  long[] times=new long[20];
  for(int i=0;i<times.length;i++)times[i]=sample();
  Arrays.sort(times);
  if(times[10]>=500000)throw new AssertionError("input waiting for video credit");
  System.out.println("ADB synthetic click-to-decode us, delayed credit 560ms median="+(times[9]+times[10])/2+" p95="+times[18]);
 }
}
