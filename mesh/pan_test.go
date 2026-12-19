package mesh
import(
 "bytes"
 "encoding/binary"
 "image"
 "testing"
 "time"
)
func panSurface(frame int)[]byte{
 const w,h=1920,1080
 src:=editorFixture()
 for y:=0;y<h;y++{
  k:=y+frame*48
  for x:=0;x<w;x++{
   pos:=(y*w+x)*4
   v:=byte((x/13*43+k/23*31)%128)
   c:=src.Pix[pos:pos+4]
   c[0],c[1],c[2]=245,245,245
   if k%23<15&&x%13<10&&(x/13*31+k%23*7+int(v))%19<9{
    c[0],c[1],c[2]=v,byte(x/10),v/2
   }
  }
 }
 return src.Pix
}
func TestRelayPanLab(t *testing.T){
 var a tileAtlas
 var out bytes.Buffer
 var png flatPNG
 var ink inkWriter
 prev:=panSurface(0)
 const w,h=1920,1080
 for i:=1;i<=4;i++{
  now:=panSurface(i)
  start:=time.Now()
  if !a.scroll(&out,now,prev,w,h,86,image.Rect(0,0,w,h),w*h){t.Fatal("scroll not detected")}
  old:=time.Since(start)
  b:=out.Bytes()
  off:=6+4*int(binary.BigEndian.Uint16(b[4:]))
  off+=2+2*int(binary.BigEndian.Uint16(b[off:]))
  start=time.Now()
  exact:=png.encode(a.pixels,nil)
  took:=time.Since(start)
  start=time.Now()
  compact:=ink.encode(a.pixels.Pix,a.pixels.Rect.Dx(),a.pixels.Rect.Dy(),0)
  spent:=time.Since(start)
  t.Logf("pan lab %d jpeg=%d png=%d ink=%d original=%v pngTime=%v inkTime=%v",i,len(b),len(exact)+off,len(compact)+off,old,took,spent)
  prev=now
 }
}
