package mesh

import (
 "bytes"
 "image"
 "image/png"
 "time"
)

// The alpha plane is a binary replacement mask, never a lossy blend.
// Unchanged pixels are read from the last committed surface by the viewer.
// Samples only decide whether to try this encoder, never which pixels to skip.
type sparseWriter struct{
 pixels []byte
 out bytes.Buffer
 pool pngPool
}
type pngPool struct{buf *png.EncoderBuffer}
func(p *pngPool)Get()*png.EncoderBuffer{return p.buf}
func(p *pngPool)Put(b *png.EncoderBuffer){p.buf=b}

func(s *sparseWriter)encode(now,old []byte,w,h,y int)[]byte{
 if len(now)!=w*h*4||len(now)!=len(old)||len(now)>6000000{return nil}
 same,count:=0,0
 for i:=0;i<len(now);i+=4*97{
  if bytes.Equal(now[i:i+4],old[i:i+4]){same++}
  count++
 }
 if same*4<count*3{return nil}
 if cap(s.pixels)<len(now){s.pixels=make([]byte,len(now))}
 mask:=s.pixels[:len(now)]
 clear(mask)
 for i:=0;i<len(now);i+=4{
  if now[i+3]!=255||old[i+3]!=255{return nil}
  if now[i]!=old[i]||now[i+1]!=old[i+1]||now[i+2]!=old[i+2]{copy(mask[i:i+4],now[i:i+4])}
 }
 enc:=png.Encoder{CompressionLevel:png.BestSpeed,BufferPool:&s.pool}
 s.out.Reset()
 s.out.Write([]byte{byte(y>>8),byte(y)})
 if enc.Encode(&s.out,&image.NRGBA{Pix:mask,Stride:w*4,Rect:image.Rect(0,0,w,h)})!=nil{return nil}
 return s.out.Bytes()
}

func(r *relayWriter)legacyBand(img *image.RGBA,p video,y,rows int)encodedBand{
 b:=r.standardBand(img,p,y,rows)
 f:=p.bands
 if !f.sparse||!f.reuse||f.force||b.err!=nil||b.kind==15||b.kind==17||
    f.dirty&(1<<uint(y/rows))!=0||len(f.prior)!=len(img.Pix)||len(b.data)<2048{return b}
 lo,hi:=y*img.Stride,b.end*img.Stride
 data:=r.sparse.encode(img.Pix[lo:hi],f.prior[lo:hi],p.width,b.end-y,y)
 if data!=nil&&len(data)*5<len(b.data)*4{b.kind=18;b.data=data}
 b.finished=time.Now()
 return b
}
