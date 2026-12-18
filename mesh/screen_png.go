package mesh

import (
 "bytes"
 "image"
 "hash/crc32"
 "compress/zlib"
 "encoding/binary"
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
 deflater *zlib.Writer
}

// A single unfiltered RGBA IDAT. GDI already supplies opaque RGBA rows.
// Avoid trying five filters on every scanline in the interactive path.
func(s *screenPNG)smaller(img *image.RGBA,prefix []byte,limit int)[]byte{
 if limit<256||!flatScreen(img){return nil}
 w,h:=img.Rect.Dx(),img.Rect.Dy()
 out:=&s.out
 out.Reset()
 out.Write(prefix)
 out.WriteString("\x89PNG\r\n\x1a\n")
 var header [25]byte
 put:=binary.BigEndian.PutUint32
 put(header[:4],13)
 copy(header[4:8],"IHDR")
 put(header[8:12],uint32(w))
 put(header[12:16],uint32(h))
 header[16],header[17]=8,6
 put(header[21:],crc32.ChecksumIEEE(header[4:21]))
 out.Write(header[:])
 start:=out.Len()
 out.WriteString("\x00\x00\x00\x00IDAT")
 if s.deflater==nil{
  s.deflater,_=zlib.NewWriterLevel(out,zlib.BestSpeed)
 }else{s.deflater.Reset(out)}
 zero:=[1]byte{}
 for y:=0;y<h;y++{
  s.deflater.Write(zero[:])
  s.deflater.Write(img.Pix[y*img.Stride:y*img.Stride+w*4])
  if out.Len()>=limit{return nil}
 }
 if s.deflater.Close()!=nil||(out.Len()+16)*100>limit*94{return nil}
 b:=out.Bytes()[start:]
 put(b[:4],uint32(len(b)-8))
 var sum [4]byte
 put(sum[:],crc32.ChecksumIEEE(b[4:]))
 out.Write(sum[:])
 out.WriteString("\x00\x00\x00\x00IEND\xae\x42\x60\x82")
 return out.Bytes()
}
