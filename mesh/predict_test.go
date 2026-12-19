package mesh

import (
 "bytes"
 "image"
 "image/color"
 "image/png"
 "testing"
 "time"
)
func TestRelayPredict(t *testing.T){
 p:=editorVideo()
 img:=&image.RGBA{Pix:p.bands.pixels,Stride:p.width*4,Rect:image.Rect(0,0,p.width,p.height)}
 var old relayWriter
 f:=flatPNG{sub:true}
 for y:=0;y<p.height;y+=144{
  b:=old.baselineEncodeBand(img,p,y,144)
  tile:=img.SubImage(image.Rect(0,y,p.width,b.end)).(*image.RGBA)
  start:=time.Now()
  data:=f.encode(tile,nil)
  t.Logf("prediction row=%d smooth=%t original=%d sub=%d elapsed=%v",y,smoothSteps(tile),len(b.data),len(data),time.Since(start))
  decoded,err:=png.Decode(bytes.NewReader(data))
  if err!=nil{t.Fatal(err)}
  for j:=0;j<b.end-y;j++{
   for x:=0;x<p.width;x++{
    if tile.RGBAAt(x,y+j)!=color.RGBAModel.Convert(decoded.At(x,j)).(color.RGBA){t.Fatal("prediction mismatch",x,y+j)}
   }
  }
 }
}

func TestRelayBandWrite(t *testing.T){
 var r relayWriter
 var wire videoWriter
 for _,n:=range []int{8192,8193,32768,32769,9000,37}{
  for _,k:=range []byte{12,13}{
   var previous,current wireSink
   data:=bytes.Repeat([]byte{byte(n)},n)
   if err:=wire.send(&previous,k,data);err!=nil{t.Fatal(err)}
   if err:=r.sendBand(&current,&wire,k,data);err!=nil{t.Fatal(err)}
   if !bytes.Equal(previous.payload.Bytes(),current.payload.Bytes()){t.Fatal("wire mismatch",n)}
   if n<=32768&&current.calls!=1{t.Fatal("fragmented band",n)}
  }
 }
}
