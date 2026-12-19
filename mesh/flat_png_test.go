package mesh

import (
 "bytes"
 "image"
 "image/color"
 "image/png"
 "testing"
)

func TestRelayFlatRGB(t *testing.T){
 src:=editorFixture()
 var f flatPNG
 for _,rect:=range []image.Rectangle{image.Rect(0,0,1920,144),image.Rect(17,298,1712,458),image.Rect(0,108,547,144)}{
  img:=src.SubImage(rect).(*image.RGBA)
  data:=f.encode(img,[]byte{8,9})
  if len(data)<2||data[0]!=8||data[1]!=9{t.Fatal("prefix")}
  decoded,err:=png.Decode(bytes.NewReader(data[2:]))
  if err!=nil||decoded.Bounds().Size()!=rect.Size(){t.Fatal(rect,err)}
  for y:=0;y<rect.Dy();y++{
   for x:=0;x<rect.Dx();x++{
    if img.RGBAAt(rect.Min.X+x,rect.Min.Y+y)!=color.RGBAModel.Convert(decoded.At(x,y)).(color.RGBA){t.Fatal("color mismatch",x,y)}
   }
  }
  old:=img.RGBAAt(rect.Min.X,rect.Min.Y)
  img.SetRGBA(rect.Min.X,rect.Min.Y,color.RGBA{})
  if f.encode(img,nil)!=nil{t.Fatal("alpha discarded")}
  img.SetRGBA(rect.Min.X,rect.Min.Y,old)
 }
}

func TestRelayBandReference(t *testing.T){
 img:=desktopFixture(1281,769)
 p:=video{profile:profile{quality:68},width:1281,height:769,bands:&bandFrame{pixels:img.Pix,prior:append([]byte(nil),img.Pix...),reuse:true},screenPNG:true}
 var r relayWriter
 if b:=r.encodeBand(img,p,0,112);b.kind!=15||len(b.data)!=4{t.Fatal("identical band")}
 img.Pix[len(img.Pix)-4]^=1
 if b:=r.encodeBand(img,p,672,112);b.kind==15{t.Fatal("missed last edge pixel")}
 p.bands.reuse=false
 if b:=r.encodeBand(img,p,0,112);b.kind==15{t.Fatal("legacy reference")}
 p.bands.reuse=true
 p.bands.prior=nil
 if b:=r.encodeBand(img,p,0,112);b.kind==15{t.Fatal("missing prior")}
}

func TestRelayNarrowReference(t *testing.T){
 img:=desktopFixture(1281,769)
 p:=video{profile:profile{quality:68},width:1281,height:769,bands:&bandFrame{pixels:img.Pix,prior:append([]byte(nil),img.Pix...),reuse:true,narrow:true},screenPNG:true}
 var r relayWriter
 img.Pix[len(img.Pix)-4]^=1
 b:=r.encodeBand(img,p,672,112)
 if b.kind!=17{t.Fatal("did not crop",b.kind)}
 x:=int(b.data[2])*256+int(b.data[3])
 tile,err:=png.Decode(bytes.NewReader(b.data[4:]))
 if err!=nil||x+tile.Bounds().Dx()!=p.width||tile.Bounds().Dy()!=97{t.Fatal(x,err)}
 for j:=0;j<97;j++{
  for i:=x;i<p.width;i++{
   if img.RGBAAt(i,j+672)!=color.RGBAModel.Convert(tile.At(i-x,j)).(color.RGBA){t.Fatal(i,j)}
  }
 }
 p.bands.force=true
 if r.encodeBand(img,p,672,112).kind==17{t.Fatal("forced frame reused")}
 p.bands.force=false
 img.Pix[672*p.width*4]^=1
 if r.encodeBand(img,p,672,112).kind==17{t.Fatal("missed distant update")}
}
