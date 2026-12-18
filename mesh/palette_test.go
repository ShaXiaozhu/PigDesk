package mesh

import (
 "bytes"
 "image"
 "image/color"
 "image/png"
 "net"
 "testing"
)

func TestRelayPalette(t *testing.T){
 var s screenPNG
 for _,n:=range []int{2,4,16,256,257,1,16}{
  img:=image.NewRGBA(image.Rect(0,0,317,33)).SubImage(image.Rect(3,2,304,31)).(*image.RGBA)
  for y:=2;y<31;y++{
   for x:=3;x<304;x++{
    i:=0
    if y==30{i=(x-3)%n}
    img.SetRGBA(x,y,color.RGBA{byte(i),byte(i>>8),byte(255-i),255})
   }
  }
  data:=s.smaller(img,[]byte{1,2},1<<20)
  if len(data)<30||data[0]!=1||data[1]!=2||(data[27]==3)!=(n<=256){t.Fatal("PNG type or prefix",n)}
  decoded,err:=png.Decode(bytes.NewReader(data[2:]))
  if err!=nil{t.Fatal(err)}
  for y:=0;y<29;y++{
   for x:=0;x<301;x++{
    if img.RGBAAt(x+3,y+2)!=color.RGBAModel.Convert(decoded.At(x,y)).(color.RGBA){t.Fatal(n,x,y)}
   }
  }
  img.SetRGBA(303,30,color.RGBA{})
  if s.exactPalette(img)!=nil{t.Fatal("discarded alpha")}
 }
}

func TestRelayInterruptedPipeline(t *testing.T){
 img:=desktopFixture(1280,720)
 p:=video{profile:profile{quality:68},width:1280,height:720,bands:&bandFrame{pixels:img.Pix},screenPNG:true}
 var r relayWriter
 a,b:=net.Pipe()
 defer a.Close()
 b.Close()
 if _,err:=r.bands(a,&videoWriter{},p);err==nil{t.Fatal("missed disconnect")}
 clear(img.Pix)
 if _,err:=r.bands(&wireSink{},&videoWriter{},p);err!=nil{t.Fatal(err)}
}
