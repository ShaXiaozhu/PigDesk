package mesh

import (
 "bytes"
 "image"
 "image/png"
)

// Only try lossless coding on UI-like areas. The sampling decision controls
// CPU cost only. Selection is always based on the actual encoded length.
func flatScreen(img *image.RGBA)bool{
 w,h:=img.Rect.Dx(),img.Rect.Dy()
 if w<8||h<2||w*h>1500000{return false}
 same,total:=0,0
 for y:=0;y<h;y+=max(1,h/14){
  for x:=1;x<w;x+=max(1,w/53){
   i:=y*img.Stride+x*4
   if bytes.Equal(img.Pix[i-4:i],img.Pix[i:i+4]){same++}
   total++
  }
 }
 return same*100>=total*62
}
type screenPNG struct{
 out bytes.Buffer
 pool *png.EncoderBuffer
}
func(s *screenPNG)Get()*png.EncoderBuffer{return s.pool}
func(s *screenPNG)Put(v *png.EncoderBuffer){s.pool=v}
func(s *screenPNG)smaller(img *image.RGBA,prefix []byte,limit int)[]byte{
 if limit<256||!flatScreen(img){return nil}
 s.out.Reset()
 s.out.Write(prefix)
 encoder:=png.Encoder{CompressionLevel:png.BestSpeed,BufferPool:s}
 if encoder.Encode(&s.out,img)!=nil||s.out.Len()*100>limit*94{return nil}
 return s.out.Bytes()
}
