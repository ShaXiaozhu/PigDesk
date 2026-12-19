package mesh

import (
 "bytes"
 "compress/zlib"
 "encoding/binary"
 "hash/crc32"
 "image"
)

// On UI strips with many antialiasing colors the normal PNG row filters
// can break repeated RGB runs. Try unfiltered RGB without changing a pixel.
// This encoder owns its buffers until the ordered sender completes Write.
type flatPNG struct{
 out bytes.Buffer
 row []byte
 sub,up bool
 z *zlib.Writer
}
func(f *flatPNG)chunk(start int){
 b:=f.out.Bytes()
 binary.BigEndian.PutUint32(b[start:],uint32(len(b)-start-8))
 var sum [4]byte
 binary.BigEndian.PutUint32(sum[:],crc32.ChecksumIEEE(b[start+4:]))
 f.out.Write(sum[:])
}
func(f *flatPNG)encode(img *image.RGBA,prefix []byte)[]byte{
 w,h:=img.Rect.Dx(),img.Rect.Dy()
 if w<1||h<1||w*h>1500000{return nil}
 f.out.Reset()
 f.out.Write(prefix)
 f.out.WriteString("\x89PNG\r\n\x1a\n")
 pos:=f.out.Len()
 f.out.WriteString("\x00\x00\x00\x00IHDR")
 var header [13]byte
 binary.BigEndian.PutUint32(header[:],uint32(w))
 binary.BigEndian.PutUint32(header[4:],uint32(h))
 header[8],header[9]=8,2
 f.out.Write(header[:])
 f.chunk(pos)
 pos=f.out.Len()
 f.out.WriteString("\x00\x00\x00\x00IDAT")
 if f.z==nil{f.z,_=zlib.NewWriterLevel(&f.out,6)}else{f.z.Reset(&f.out)}
 if cap(f.row)<1+3*w{f.row=make([]byte,1+3*w)}
 row:=f.row[:1+3*w]
 for y:=0;y<h;y++{
  src:=img.Pix[y*img.Stride:][:4*w]
  for x:=0;x<w;x++{
   if src[4*x+3]!=255{return nil}
   row[1+3*x],row[2+3*x],row[3+3*x]=src[4*x],src[4*x+1],src[4*x+2]
  }
  // PNG Sub is reversible modulo 256. Work backwards to keep the
  // original left neighbour available, including at odd widths.
  if f.up&&y>0{
   row[0]=2
   prev:=img.Pix[(y-1)*img.Stride:][:4*w]
   for i:=0;i<w;i++{
    row[1+3*i]-=prev[4*i];row[2+3*i]-=prev[4*i+1];row[3+3*i]-=prev[4*i+2]
   }
  }else if f.sub{
   row[0]=1
   for i:=len(row)-1;i>=4;i--{row[i]-=row[i-3]}
  }else{row[0]=0}
  if _,err:=f.z.Write(row);err!=nil{return nil}
 }
 if f.z.Close()!=nil{return nil}
 f.chunk(pos)
 f.out.WriteString("\x00\x00\x00\x00IEND\xaeB\x60\x82")
 return f.out.Bytes()
}

// Estimate the frequency of small nonzero horizontal RGB differences.
// This only chooses an encoder. Every source pixel is still encoded.
func smoothSteps(img *image.RGBA)bool{
 w,h:=img.Rect.Dx(),img.Rect.Dy()
 steps,total:=0,0
 for y:=0;y<h;y+=max(1,h/19){
  row:=img.Pix[y*img.Stride:][:4*w]
  for x:=1+y%7;x<w;x+=19{
   i:=x*4
   a,b,c:=row[i]-row[i-4],row[i+1]-row[i-3],row[i+2]-row[i-2]
   total++
   if a|b|c!=0&&a+8<=16&&b+8<=16&&c+8<=16{steps++}
  }
 }
 return total>0&&steps*100>=total*2
}
