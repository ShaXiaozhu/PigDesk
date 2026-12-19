package mesh

import (
 "bytes"
 "compress/zlib"
 "encoding/binary"
 "image"
 "io"
 "time"
)

// Independent opaque RGB strips. A background bitmap separates repeated
// paper pixels from the remaining colour stream. A second bitmap marks
// colour changes in that stream. Byte differences wrap modulo 256.
type inkWriter struct{
 dense,planar,vertical bool
 planes []byte
 raw []byte
 out bytes.Buffer
 z,tail *zlib.Writer
}
func inkBackground(src []byte) (uint32,bool){
 var bins [64]struct{key uint32;hits int}
 best,count,total:=uint32(0),0,0
 for i:=0;i+4<=len(src);i+=4*211{
  c:=binary.LittleEndian.Uint32(src[i:])
  e:=&bins[(c*2654435761)>>26]
  if e.hits==0{e.key=c}
  if e.key==c{e.hits++}else{e.hits--}
  if e.hits>count{best,count=c,e.hits}
  total++
 }
 return best,total>0&&count*6>=total
}
func(f *inkWriter)encode(src []byte,w,h,y int)[]byte{
 n:=w*h
 if n<4096||n>1500000||len(src)!=4*n{return nil}
 bg,ok:=inkBackground(src)
 if !ok{return nil}
 // Select a predictor from a small sample, then verify every copy.
 // Prediction never crosses a strip boundary or depends on an older frame.
 vertical:=false
 if f.vertical&&h>1{
  same:=0
  for i:=0;i<128;i++{
   pos:=(w+i*(n-w)/128)*4
   if binary.LittleEndian.Uint32(src[pos:])==binary.LittleEndian.Uint32(src[pos-w*4:]){same++}
  }
  vertical=same>=116
 }
 mask:=(n+7)/8
 start:=3+2*mask
 if cap(f.raw)<start+3*n{f.raw=make([]byte,start+3*n)}
 b:=f.raw[:start]
 clear(b)
 binary.LittleEndian.PutUint32(b,bg&0xffffff)
 var r,g,blue byte
 k:=0
 for j:=0;j<n;j++{
  p:=src[j*4:][:4]
  if p[3]!=255{return nil}
  predicted:=bg
  if vertical&&j>=w{predicted=binary.LittleEndian.Uint32(src[4*(j-w):])}
  if binary.LittleEndian.Uint32(p)==predicted{
   b[3+j/8]|=1<<uint(j%8)
   continue
  }
  if p[0]!=r||p[1]!=g||p[2]!=blue{
   b[3+mask+k/8]|=1<<uint(k%8)
   b=append(b,p[0]-r,p[1]-g,p[2]-blue)
   r,g,blue=p[0],p[1],p[2]
  }
  k++
 }
 // Dense colour runs benefit more from the original planar stream.
 if vertical&&len(b)-start>=3*16384{
  f.vertical=false
  out:=f.encode(src,w,h,y)
  f.vertical=true
  return out
 }
 if len(b)>start+2*n{return nil}
 f.out.Reset()
 var hdr [10]byte
 binary.BigEndian.PutUint16(hdr[:],uint16(y))
 binary.BigEndian.PutUint16(hdr[2:],uint16(w))
 binary.BigEndian.PutUint16(hdr[4:],uint16(h))
 size:=uint32(len(b))
 if vertical{size|=1<<30}
 // Keep the first strip and sparse text unchanged. For long runs of
 // changing colors, separate the three delta streams before DEFLATE.
 count:=(len(b)-start)/3
 if f.planar&&y>0&&count>=16384{
  size|=1<<31
  if cap(f.planes)<3*count{f.planes=make([]byte,3*count)}
  planes:=f.planes[:3*count]
  for i:=0;i<count;i++{
   planes[i],planes[i+count],planes[i+count*2]=b[start+3*i],b[start+3*i+1],b[start+3*i+2]
  }
  copy(b[start:],planes)
 }
 binary.BigEndian.PutUint32(hdr[6:],size)
 f.out.Write(hdr[:])
 // Keep the first block fast. Compress later RGB blocks more densely
 // while the preceding block is already crossing the relay.
 z:=&f.z
 if y>0{z=&f.tail}
 if *z==nil{
  level:=3
  if f.dense||y>0{level=6}
  *z,_=zlib.NewWriterLevel(&f.out,level)
 }else{(*z).Reset(&f.out)}
 if _,err:=(*z).Write(b);err!=nil||(*z).Close()!=nil||f.out.Len()>2097152{return nil}
 return f.out.Bytes()
}

// Validate both input and output sizes before allocating or writing.
func DecodeInk(data,dst []byte)bool{
 if len(data)<11||len(data)>2097152{return false}
 w,h:=int(binary.BigEndian.Uint16(data[2:])),int(binary.BigEndian.Uint16(data[4:]))
 n:=w*h
 if w<2||w>3840||h<2||h>3840||n>1500000||len(dst)!=4*n{return false}
 mask:=(n+7)/8
 at:=3+2*mask
 header:=binary.BigEndian.Uint32(data[6:])
 planar:=header>>31!=0
 vertical:=header&(1<<30)!=0
 size:=int(header&0x3fffffff)
 if size<at||size>at+2*n||(size-at)%3!=0{return false}
 input:=bytes.NewReader(data[10:])
 z,e:=zlib.NewReader(input)
 if e!=nil{return false}
 defer z.Close()
 b:=make([]byte,size)
 if _,e=io.ReadFull(z,b);e!=nil{return false}
 var extra [1]byte
 if m,e:=z.Read(extra[:]);m!=0||e!=io.EOF||input.Len()!=0{return false}
 if planar{
  count:=(size-at)/3
  if count<16384||binary.BigEndian.Uint16(data)==0{return false}
  // dst is at least 4*n bytes. Use it as temporary storage before
  // constructing RGBA to avoid a second allocation in the decoder.
  for i:=0;i<count;i++{
   dst[i*3],dst[i*3+1],dst[i*3+2]=b[at+i],b[at+count+i],b[at+2*count+i]
  }
  copy(b[at:],dst[:3*count])
 }
 var r,g,blue byte
 k:=0
 for j:=0;j<n;j++{
  p:=dst[j*4:][:4]
  if b[3+j/8]&(1<<uint(j%8))!=0{
   if vertical&&j>=w{
    copy(p,dst[(j-w)*4:][:4])
    continue
   }
   p[0],p[1],p[2],p[3]=b[0],b[1],b[2],255
   continue
  }
  if b[3+mask+k/8]&(1<<uint(k%8))!=0{
   if at+3>len(b){return false}
   r+=b[at];g+=b[at+1];blue+=b[at+2]
   at+=3
  }
  k++
  p[0],p[1],p[2],p[3]=r,g,blue,255
 }
 return at==size
}

func(r *relayWriter)encodeBand(img *image.RGBA,p video,y,rows int)encodedBand{
 f:=p.bands
 r.ink.planar=f.planar
 r.ink.vertical=f.vertical
 if !f.ink{return r.legacyBand(img,p,y,rows)}
 if f.revisit&&!f.force&&p.screenPNG{
  start:=time.Now()
  end:=min(p.height,y+rows)
  if p.height-end<16{end=p.height}
  lo,hi:=y*img.Stride,end*img.Stride
  src:=img.Pix[lo:hi]
  // Keep the cheap unchanged-strip marker ahead of a cache lookup.
  clean:=f.reuse&&len(f.prior)==len(img.Pix)&&f.dirty&(1<<uint(y/rows))==0
  if len(src)<=1536*1024&&(!clean||!bytes.Equal(src,f.prior[lo:hi])){
   if kind,data:=r.history.lookup(src,y,p.width,p.quality);kind!=0{
    return encodedBand{end:end,kind:kind,data:data,started:start,finished:time.Now()}
   }
   b:=r.freshBand(img,p,y,rows)
   r.history.remember(src,y,p.width,p.quality,b)
   b.started=start;b.finished=time.Now()
   return b
  }
 }
 return r.freshBand(img,p,y,rows)
}
func(r *relayWriter)freshBand(img *image.RGBA,p video,y,rows int)encodedBand{
 f:=p.bands
 start:=time.Now()
 end:=min(p.height,y+rows)
 if p.height-end<16{end=p.height}
 lo,hi:=y*img.Stride,end*img.Stride
 src:=img.Pix[lo:hi]
 dense:=!f.reuse||f.force||len(f.prior)!=len(img.Pix)||f.dirty&(1<<uint(y/rows))!=0
 if !dense{
  // Sampling only chooses a codec. Never use it to infer equality.
  changed:=0
  for i:=0;i<64;i++{
   j:=(len(src)/4*i/64)*4
   if binary.LittleEndian.Uint32(src[j:])!=binary.LittleEndian.Uint32(f.prior[lo+j:]){changed++}
  }
  dense=changed>=40
 }
 var data []byte
 if dense{
  data=r.ink.encode(src,p.width,end-y,y)
  if (len(data)>=1200||f.vertical&&len(data)>0)&&len(data)*16<=p.width*(end-y){
   return encodedBand{end:end,kind:20,data:data,started:start,finished:time.Now()}
  }
 }
 b:=r.legacyBand(img,p,y,rows)
 b.started=start
 if b.err!=nil||b.kind!=12&&b.kind!=13||len(b.data)<4096{return b}
 if !dense{data=r.ink.encode(src,p.width,end-y,y)}
 if data!=nil&&len(data)*10<=len(b.data)*9{b.kind=20;b.data=data}
 b.finished=time.Now()
 return b
}
