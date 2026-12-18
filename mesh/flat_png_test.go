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
