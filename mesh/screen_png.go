package mesh

import (
 "bytes"
 "image"
 "image/color"
 "encoding/binary"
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
 indices []byte
 indexed bool
 out bytes.Buffer
 pool *png.EncoderBuffer
}
func(s *screenPNG)Get()*png.EncoderBuffer{return s.pool}
func(s *screenPNG)Put(v *png.EncoderBuffer){s.pool=v}
func(s *screenPNG)smaller(img *image.RGBA,prefix []byte,limit int)[]byte{
 return s.smallerPrepared(img,prefix,limit,limit>=256&&flatScreen(img),false,nil)
}

// With the strip still pinned, classification and exact indices computed
// by the ordered lane can be handed to its PNG candidate. A failed palette
// scan is also definitive for this strip, not an invitation to repeat it.
// The palette points into s.indices; its lifetime ends before the lane is
// reused. Retain the original PNG and byte-length selection unchanged.
func(s *screenPNG)smallerPrepared(img *image.RGBA,prefix []byte,limit int,flat,paletteReady bool,indexed *image.Paletted)[]byte{
 s.indexed=false
 if limit<256||!flat{return nil}
 if !paletteReady{indexed=s.exactPalette(img)}
 s.out.Reset()
 s.out.Write(prefix)
 encoder:=png.Encoder{CompressionLevel:png.BestSpeed,BufferPool:s}
 if indexed!=nil{
  if encoder.Encode(&s.out,indexed)==nil&&s.out.Len()*100<=limit*94{s.indexed=true;return s.out.Bytes()}
 }
 return s.originalPNG(img,prefix,limit)
}

func(s *screenPNG)originalPNG(img *image.RGBA,prefix []byte,limit int)[]byte{
 s.out.Reset()
 s.out.Write(prefix)
 encoder:=png.Encoder{CompressionLevel:png.BestSpeed,BufferPool:s}
 if encoder.Encode(&s.out,img)!=nil||s.out.Len()*100>limit*94{return nil}
 return s.out.Bytes()
}

// Use indices only when every pixel is exactly representable. Never round
// antialiasing colors or discard alpha. The indices belong to this encoder.
func(s *screenPNG)exactPalette(img *image.RGBA)*image.Paletted{
 w,h:=img.Rect.Dx(),img.Rect.Dy()
 if cap(s.indices)<w*h{s.indices=make([]byte,w*h)}
 pixels:=s.indices[:w*h]
 table:=make(map[uint32]byte)
 palette:=make(color.Palette,0,16)
 var last uint32
 var index byte
 for y:=0;y<h;y++{
  row:=img.Pix[y*img.Stride:][:w*4]
  for x:=0;x<w;x++{
   v:=binary.LittleEndian.Uint32(row[x*4:])
   if v!=last||len(palette)==0{
    if v>>24!=255{return nil}
    i,ok:=table[v]
    if !ok{
     if len(palette)==256{return nil}
     i=byte(len(palette))
     palette=append(palette,color.RGBA{byte(v),byte(v>>8),byte(v>>16),255})
     table[v]=i
    }
    index,last=i,v
   }
   pixels[y*w+x]=index
  }
 }
 return &image.Paletted{Pix:pixels,Stride:w,Rect:image.Rect(0,0,w,h),Palette:palette}
}
