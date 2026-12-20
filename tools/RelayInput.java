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
 static void editor(String region)throws Exception{
  boolean live=!region.isEmpty();
  try(Socket s=new Socket("127.0.0.1",38746)){
   s.setSoTimeout(10000);
   DataInputStream in=new DataInputStream(s.getInputStream());
   if(live){
    s.setSoTimeout(34000);
    if(in.read()!=1){System.out.println(region+" relay unavailable");return;}
   }
   int[] frame=new int[1920*1080];
   int[][] reference=new int[4][];
   int passes=live?(region.startsWith("HKG")?7:region.equals("NYC")?11:23):15;
   byte[][] saved=new byte[24][];
   int extra=region.startsWith("HKG")?3:0;
   int[] planarBase=null;
   for(int pass=0;pass<passes+extra;pass++){
    int masks=0;
    if(live&&pass==passes-2)reference[3]=frame.clone();
    if(live&&pass==passes-1)frame=reference[3].clone();
    if(live&&pass>=9&&pass<=12&&pass<passes-6)frame[0]&=0xff00ffff;
    if(live&&in.read()!=2)throw new EOFException();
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
     if(kind==21){
      int slot=data[0]&255;
      if(pass<passes||slot>=saved.length)throw new AssertionError("bad replay");
      if(size>1)saved[slot]=Arrays.copyOfRange(data,1,size);
      byte[] item=saved[slot];
      if(item==null)throw new AssertionError("empty replay");
      kind=item[0]&255;data=Arrays.copyOfRange(item,1,item.length);
     }
     if(kind==13){
      kind=data[0];
      ByteArrayInputStream compressed=new ByteArrayInputStream(data,4,data.length-4);
      byte[] raw=new byte[((data[1]&255)<<16)|((data[2]&255)<<8)|(data[3]&255)];
      try(DataInputStream z=new DataInputStream(new java.util.zip.InflaterInputStream(compressed))){z.readFully(raw);}
      data=raw;
     }
     if(kind==15){
      if(pass<9||size!=4||((data[0]&255)*256+(data[1]&255))!=y)throw new IOException("reuse order");
      y+=((data[2]&255)*256+(data[3]&255));
      continue;
     }
     if(kind==17){
      if(!(pass==14||live&&pass>=5)||((data[0]&255)*256+(data[1]&255))!=y)throw new IOException("crop order");
      int x=(data[2]&255)*256+(data[3]&255);
      Bitmap tile=BitmapFactory.decodeByteArray(data,4,data.length-4);
      if(tile==null||x!=32||tile.getWidth()!=32||tile.getHeight()!=144)throw new IOException("crop geometry");
      tile.getPixels(frame,y*1920+x,1920,0,0,32,144);
      y+=144;
      tile.recycle();
      cpu+=System.nanoTime()-last;
      continue;
     }
     if(kind==20){
      if(!live||pass<passes&&(pass<passes-6||pass>=passes-2))throw new AssertionError("unexpected ink");
      DataInputStream d=new DataInputStream(new ByteArrayInputStream(data));
      int row=d.readUnsignedShort(),w=d.readUnsignedShort(),h=d.readUnsignedShort(),raw=d.readInt();
      boolean planar=raw<0,vertical=(raw&0x40000000)!=0,compact=(raw&0x20000000)!=0;raw&=0x1fffffff;
      if(row!=y||w!=1920||h<2||y+h>1080||raw<0||raw>4000000)throw new AssertionError("ink header");
      byte[] buf=new byte[raw];
      try(DataInputStream z=new DataInputStream(new java.util.zip.InflaterInputStream(d))){z.readFully(buf);if(z.read()!=-1)throw new AssertionError("ink length");}
      int n=w*h,mask=(n+7)/8,at=3+mask*2,k=0,r=0,g=0,blue=0;
      if(compact){
       if(!vertical||row==0||h%8!=0||raw<3+2*w+2*(h/8))throw new AssertionError("compact mask");
       int col=h/8,pos=3;
       byte[] decoded=new byte[at+raw];
       System.arraycopy(buf,0,decoded,0,3);
       for(int part=0;part<2;part++){
        for(int x=0;x<w;x++){
         if(pos>=raw)throw new AssertionError("compact mask bounds");
         int off=3+part*mask+x*col,mode=buf[pos++]&255;
         if(mode==0&&x>0)System.arraycopy(decoded,off-col,decoded,off,col);
         else if(mode==1&&raw-pos>=col){System.arraycopy(buf,pos,decoded,off,col);pos+=col;}
         else throw new AssertionError("compact mask marker");
        }
       }
       System.arraycopy(buf,pos,decoded,at,raw-pos);
       raw=at+raw-pos;
       buf=decoded;
      }
      if(raw<at||raw>at+2*n||(raw-at)%3!=0)throw new AssertionError("ink size");
      if(planar){
       int count=(raw-at)/3;
       if(count<16384||row==0||(raw-at)%3!=0)throw new AssertionError("planes");
       byte[] old=buf.clone();
       for(int i=0;i<count;i++){
        buf[at+3*i]=old[at+i];buf[at+3*i+1]=old[at+count+i];buf[at+3*i+2]=old[at+2*count+i];
       }
      }
      int bg=0xff000000|((buf[0]&255)<<16)|((buf[1]&255)<<8)|(buf[2]&255);
      for(int j=0;j<n;j++){
       int rgb=bg;
       int index=vertical?(j%w)*h+j/w:j,change=vertical?index:k;
       if((buf[3+index/8]&(1<<(index%8)))==0){
        if((buf[3+mask+change/8]&(1<<(change%8)))!=0){
         r=(r+buf[at++])&255;g=(g+buf[at++])&255;blue=(blue+buf[at++])&255;
        }
        k++;
        rgb=0xff000000|(r<<16)|(g<<8)|blue;
       }
       frame[y*w+j]=rgb;
      }
      if(at!=raw)throw new AssertionError("ink tail");
      y+=h;cpu+=System.nanoTime()-last;
      continue;
     }
     if(kind==18){
      if(!live||pass!=passes-1||((data[0]&255)*256+(data[1]&255))!=y)throw new AssertionError("unexpected mask");
      Bitmap mask=BitmapFactory.decodeByteArray(data,2,data.length-2);
      if(mask==null||mask.getWidth()!=1920)throw new AssertionError("mask geometry");
      int[] buf=new int[1920*mask.getHeight()];
      mask.getPixels(buf,0,1920,0,0,1920,mask.getHeight());
      for(int j=0;j<buf.length;j++){
       if(j%64==0){
        if(buf[j]!=0xfffa0183)throw new AssertionError("changed color");
        frame[y*1920+j]=buf[j];
       }else if(buf[j]!=0||frame[y*1920+j]!=reference[3][y*1920+j])throw new AssertionError("changed background");
      }
      y+=mask.getHeight();mask.recycle();masks++;
      cpu+=System.nanoTime()-last;
      continue;
     }
     if(kind!=12||((data[0]&255)*256+(data[1]&255))!=y)throw new IOException("band order");
     Bitmap b=BitmapFactory.decodeByteArray(data,2,data.length-2);
     if(b==null||b.getWidth()!=1920)throw new IOException("invalid strip");
     if(pass>=4&&(!live||pass>=9&&pass<=12||pass>=passes-6))b.getPixels(frame,y*1920,1920,0,0,1920,b.getHeight());
     y+=b.getHeight();
     b.recycle();
     cpu+=System.nanoTime()-last;
    }
    if(live&&pass>=passes-6&&pass<passes-2){
     if((pass-(passes-6))%2==0)planarBase=frame.clone();
     else if(!Arrays.equals(planarBase,frame))throw new AssertionError("planar pixels");
    }
    if(pass==passes)reference[0]=frame.clone();
    if(pass==passes+2&&(total>64||!Arrays.equals(reference[0],frame)))throw new AssertionError("return pixels");
    if(live&&pass==passes-1&&masks==0)throw new AssertionError("no sparse strips");
    if(y!=1080)throw new IOException("height");
    if(!live&&pass>=5&&pass<9)reference[pass-5]=frame.clone();
    if(!live&&pass==14){for(int j=288;j<720;j++)for(int i=32;i<64;i++)if(((frame[j*1920+i]>>16)&255)!=214)throw new IOException("crop pixel");}
    if(live&&pass>=9&&pass<=12&&pass<passes-6){
     if(pass<=10)reference[pass-9]=frame.clone();
     else if(!Arrays.equals(reference[pass-11],frame))throw new AssertionError("post-patch mismatch");
    }
    if(!live&&pass>=9&&pass<13&&!Arrays.equals(reference[pass-9],frame))throw new IOException("reconstructed frame changed");
    System.out.println((live?region+" relay Android pass=":"Editor ADB 4Mbps+140ms pass=")+pass+" bytes="+total+" first="+(first-start)/1000000+" received="+(last-start)/1000000+" ready="+(System.nanoTime()-start)/1000000+" decode="+cpu/1000000);
   }
  }
 }
 public static void main(String[] args)throws Exception{
  long[] times=new long[20];
  for(int i=0;i<times.length;i++)times[i]=sample();
  editor("");
  for(String region:new String[]{"Tokyo","NYC","HKG1","HKG2","HKG3"})try{editor(region);}catch(IOException e){System.out.println(region+" relay incomplete "+e);}
  Arrays.sort(times);
  if(times[10]>=500000)throw new AssertionError("input waiting for video credit");
  System.out.println("ADB synthetic click-to-decode us, delayed credit 560ms median="+(times[9]+times[10])/2+" p95="+times[18]);
 }
}
