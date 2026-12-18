import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
public class RelayDecode {
 public static void main(String[] args) {
  for (String mode:new String[]{"false","true"}) {
   long elapsed=0;
   for(int pass=0;pass<6;pass++){
    int rows=0;
    long start=System.nanoTime();
    for(int i=0;i<8;i++){
     Bitmap b=BitmapFactory.decodeFile("/data/local/tmp/pigdesk-relay-lab/"+mode+"-"+i);
     if(b==null||b.getWidth()!=1920)throw new AssertionError("width");
     if(mode.equals("true")&&b.getPixel(0,0)!=0xfffbfbfb)throw new AssertionError("color");
     if(pass==0&&mode.equals("true")){
      int[] row=new int[1920];
      for(int j=0;j<b.getHeight();j++){
       b.getPixels(row,0,1920,0,j,1920,1);
       int y=rows+j;
       for(int x=0;x<1920;x++){
        boolean ink=y%51<18&&x>320&&x<1536&&x%21<15&&(x*7+y*11)%17<9;
        if(row[x]!=(ink?0xff282828:0xfffbfbfb))throw new AssertionError("pixel mismatch");
       }
      }
     }
     rows+=b.getHeight();b.recycle();
    }
    if(rows!=1080)throw new AssertionError("height");
    if(pass!=0)elapsed+=System.nanoTime()-start;
   }
   System.out.println("Android decode lossless="+mode+" avgMillis="+elapsed/5000000.0);
  }
 }
}
