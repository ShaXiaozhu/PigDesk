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
     Bitmap b=BitmapFactory.decodeFile("/data/local/tmp/pd144/"+mode+"-"+i);
     if(b==null||b.getWidth()!=1920)throw new AssertionError("width");
     if(mode.equals("true")&&b.getPixel(0,0)!=0xfffbfbfb)throw new AssertionError("color");
     rows+=b.getHeight();b.recycle();
    }
    if(rows!=1080)throw new AssertionError("height");
    if(pass!=0)elapsed+=System.nanoTime()-start;
   }
   System.out.println("Android decode lossless="+mode+" avgMillis="+elapsed/5000000.0);
  }
 }
}
