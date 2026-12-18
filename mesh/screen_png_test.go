package mesh

import (
 "bytes"
 "encoding/binary"
 "image"
 "image/color"
 "image/png"
 "testing"
)

func desktopFixture(w,h int)*image.RGBA{
 img:=image.NewRGBA(image.Rect(0,0,w,h))
 for y:=0;y<h;y++{
  for x:=0;x<w;x++{
   i:=(y*w+x)*4
   shade:=byte(251)
   if y%51<18&&x>w/6&&x<w*4/5&&x%21<15&&(x*7+y*11)%17<9{shade=40}
   img.Pix[i],img.Pix[i+1],img.Pix[i+2],img.Pix[i+3]=shade,shade,shade,255
  }
 }
 return img
}

func TestRelayLossless(t *testing.T){
 for _,d:=range [][3]int{{1280,720,68},{1920,1080,86},{1281,769,68}}{
  w,h,q:=d[0],d[1],d[2]
  img:=desktopFixture(w,h)
  baseline:=0
  for _,enabled:=range []bool{false,true}{
   var transport relayWriter
   sink:=&wireSink{}
   p:=video{profile:profile{quality:q},width:w,height:h,bands:&bandFrame{pixels:img.Pix},screenPNG:enabled}
   total,err:=transport.bands(sink,&videoWriter{},p)
   if err!=nil{t.Fatal(err)}
   if !enabled{baseline=total;continue}
   first,rows:=0,0
   for sink.payload.Len()>0{
    header:=binary.BigEndian.Uint32(sink.payload.Next(4))
    data:=sink.payload.Next(int(header&0xffffff))
    if first==0{first=len(data)+4}
    if header>>24!=12||int(binary.BigEndian.Uint16(data))!=rows{t.Fatal("band sequence")}
    piece,e:=png.Decode(bytes.NewReader(data[2:]))
    if e!=nil||piece.Bounds().Dx()!=w{t.Fatal("expected lossless text",e)}
    for y:=0;y<piece.Bounds().Dy();y++{
     for x:=0;x<w;x++{
      if img.RGBAAt(x,y+rows)!=color.RGBAModel.Convert(piece.At(x,y)).(color.RGBA){t.Fatal("pixel mismatch",x,y+rows)}
     }
    }
    rows+=piece.Bounds().Dy()
   }
   if rows!=h||total>=baseline{t.Fatal("no reduction",total,baseline)}
   t.Logf("%dx%d q=%d before=%d after=%d first=%d encode=%v",w,h,q,baseline,total,first,p.bands.encode)
  }
 }
}
func TestRelayTextureFallback(t *testing.T){
 img:=desktopFixture(1280,720)
 for i:=range img.Pix{img.Pix[i]=byte(i*79+i/93)}
 if flatScreen(img){t.Fatal("texture classification")}
 var writer relayWriter
 var baseline []byte
 for _,enabled:=range []bool{false,true}{
  sink:=&wireSink{}
  p:=video{profile:profile{quality:68},width:1280,height:720,bands:&bandFrame{pixels:img.Pix},screenPNG:enabled}
  if _,err:=writer.bands(sink,&videoWriter{},p);err!=nil{t.Fatal(err)}
  if enabled&&!bytes.Equal(baseline,sink.payload.Bytes()){t.Fatal("altered fallback")}
  baseline=sink.payload.Bytes()
 }
}
