package mesh

import (
 "image"
 "image/color"
 "io"
 "net"
 "testing"
 "time"
)

// Synthetic 1080p editor. Flat and antialiased rows, colored controls,
// gradient bars and a textured preview. No real user data.
func editorFixture()*image.RGBA{
 img:=image.NewRGBA(image.Rect(0,0,1920,1080))
 for y:=0;y<1080;y++{
  for x:=0;x<1920;x++{
   c:=color.RGBA{246,247,248,255}
   switch{
   case y<55||y>1048:
    c=color.RGBA{byte(15+x/32),byte(50+y%31),byte(90+x/18),255}
   case x<300:
    if y%40<34{c=color.RGBA{byte(50+y/40),74,89,255}}
   case x>1450&&y>300&&y<650:
    c=color.RGBA{byte(x*y/94),byte(y+x/5),byte(x+y/3),255}
   case y%29<15&&x>368&&x<1500-y%7*24&&x%17<12:
    v:=byte((x/17*53+y/29*19)%256)
    if (x%17*9+y%29*7+int(v))%13<6{
     c=color.RGBA{v/2,byte(20+x/120),v,255}
    }
   }
   img.SetRGBA(x,y,c)
  }
 }
 return img
}
func editorVideo()video{
 return video{profile:profile{quality:86},width:1920,height:1080,bands:&bandFrame{pixels:editorFixture().Pix},screenPNG:true}
}
func TestRelayEditor(t *testing.T){
 p:=editorVideo()
 var r relayWriter
 var wire videoWriter
 for i:=0;i<4;i++{
  sink:=&wireSink{}
  start:=time.Now()
  size,err:=r.bands(sink,&wire,p)
  if err!=nil{t.Fatal(err)}
  t.Logf("editor 1080p pass=%d bytes=%d wall=%v",i,size,time.Since(start))
 }
}
type editorPacer struct{net.Conn}
func(c editorPacer)Write(b []byte)(int,error){
 time.Sleep(time.Duration(len(b))*2*time.Microsecond)
 return c.Conn.Write(b)
}
func serveEditor(t *testing.T,l *net.TCPListener){
 p:=editorVideo()
 var r relayWriter
 var wire videoWriter
 l.SetDeadline(time.Now().Add(15*time.Second))
 conn,err:=l.Accept()
 if err!=nil{t.Fatal(err)}
 defer conn.Close()
 for i:=0;i<15;i++{
  // Two identical four-frame sequences, first independent, then with
  // reuse. Five bands change (including both edges) and three stay fixed.
  if i>=5{
   if i==5||i==9{p=editorVideo()}
   phase:=(i-5)%4
   p.bands.prior=append([]byte(nil),p.bands.pixels...)
   p.bands.reuse=i>=9
   for _,band:=range []int{0,1,5,6,7}{
    for y:=band*144;y<min(1080,(band+1)*144);y++{
     for x:=0;x<1920;x++{
      offset:=(y*1920+x)*4
      p.bands.pixels[offset]^=byte(1<<phase)
     }
    }
   }
  }
  if i>=13{
   // Five large changes plus a narrow update in each of three expensive
   // middle strips. Same geometry, alternate the color to force a refresh.
   p.bands.narrow=i==14
   for y:=288;y<720;y++{
    for x:=32;x<64;x++{
     off:=(y*1920+x)*4
     p.bands.pixels[off]=byte(200+i)
    }
   }
  }
  conn.SetReadDeadline(time.Now().Add(10*time.Second))
  var request [1]byte
  if _,err:=io.ReadFull(conn,request[:]);err!=nil{t.Fatal(err)}
  time.Sleep(140*time.Millisecond)
  if _,err:=r.bands(editorPacer{conn},&wire,p);err!=nil{t.Fatal(err)}
 }
}
