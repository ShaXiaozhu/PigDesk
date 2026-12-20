package mesh

import (
 "bytes"
 "compress/zlib"
 "encoding/binary"
 "image"
 "io"
 "sync"
 "time"
)

// Independent opaque RGB strips. A background bitmap separates repeated
// paper pixels from the remaining colour stream. A second bitmap marks
// colour changes in that stream. Byte differences wrap modulo 256.
type inkWriter struct{
 dense,planar,vertical,fastMasks bool
 packedMasks []byte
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
 if !ok{
  // A short lead strip may contain only a toolbar gradient. Allow
  // ink there if horizontal runs look compressible. The complete
  // encoder still visits every original pixel.
  if !f.fastMasks||y!=0{return nil}
  repeated:=0
  for i:=0;i<64;i++{
   j:=4*(1+(i*17389)%(n-1))
   if binary.LittleEndian.Uint32(src[j:])==binary.LittleEndian.Uint32(src[j-4:]){repeated++}
  }
  if repeated<40{return nil}
 }
 // Keep the first strip cheap. On later strips use column-major
 // pixel coordinates for both masks, preserving RGB stream order.
 columns:=f.vertical&&y>0
 mask:=(n+7)/8
 start:=3+2*mask
 if cap(f.raw)<start+3*n{f.raw=make([]byte,start+3*n)}
 b:=f.raw[:start]
 clear(b)
 binary.LittleEndian.PutUint32(b,bg&0xffffff)
 if columns&&h%8==0{
  // The negotiated column layout is byte-aligned for ordinary desktop
  // strips. Advance the mask byte by a constant column stride, rather
  // than converting two independent bit coordinates on every pixel.
  // Keep the exact original row-major color stream and wire format.
  var ok bool
  b,ok=columnInk(b,src,w,h,bg)
  if !ok{return nil}
 }else{
  var r,g,blue byte
  k,bit:=0,0
  for j:=0;j<n;j++{
   p:=src[j*4:][:4]
   if p[3]!=255{return nil}
   index,change:=j,k
   if columns{
    index=bit
    change=index
    bit+=h
    if bit>=n{bit-=n-1}
   }
   if binary.LittleEndian.Uint32(p)==bg{
    b[3+index/8]|=1<<uint(index%8)
    continue
   }
   if p[0]!=r||p[1]!=g||p[2]!=blue{
    b[3+mask+change/8]|=1<<uint(change%8)
    b=append(b,p[0]-r,p[1]-g,p[2]-blue)
    r,g,blue=p[0],p[1],p[2]
   }
   k++
  }
 }
 if len(b)>start+2*n{return nil}
 f.out.Reset()
 var hdr [10]byte
 binary.BigEndian.PutUint16(hdr[:],uint16(y))
 binary.BigEndian.PutUint16(hdr[2:],uint16(w))
 binary.BigEndian.PutUint16(hdr[4:],uint16(h))
 var flags uint32
 if columns{flags|=1<<30}
 // Keep the first strip and sparse text unchanged. For long runs of
 // changing colors, separate the three delta streams before DEFLATE.
 count:=(len(b)-start)/3
 if f.planar&&y>0&&count>=16384{
  flags|=1<<31
  if cap(f.planes)<3*count{f.planes=make([]byte,3*count)}
  planes:=f.planes[:3*count]
  for i:=0;i<count;i++{
   planes[i],planes[i+count],planes[i+count*2]=b[start+3*i],b[start+3*i+1],b[start+3*i+2]
  }
  copy(b[start:],planes)
 }
 // The two column-major masks may have long identical column runs
 // (e.g. text, window chrome and a flat background). Represent each
 // column as either a one-byte repeat marker or a literal. This
 // reduces the bytes that DEFLATE has to visit. Do not use the mode
 // for unaligned masks or when the raw masks do not shrink enough.
 if f.fastMasks&&columns&&h%8==0{
  packed:=f.packMasks(b[:start],w,h)
  if len(packed)*3<=start*2{
   flags|=1<<29
   f.packedMasks=append(packed,b[start:]...)
   b=f.packedMasks
  }
 }
 binary.BigEndian.PutUint32(hdr[6:],uint32(len(b))|flags)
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

// columnInk fills the already reserved masks and appends exactly the
// same RGB deltas as the general bit-coordinate implementation. It is
// only called with a byte-aligned column height and a preallocated
// buffer of at least len(b)+3*w*h. No source samples are skipped.
func columnInk(b,src []byte,w,h int,bg uint32)([]byte,bool){
 col:=h/8
 mask:=w*col
 background,changes:=b[3:3+mask],b[3+mask:]
 previous:=uint32(0xff000000)
 for y:=0;y<h;y++{
  row:=src[y*w*4:(y+1)*w*4]
  bit:=byte(1<<uint(y&7))
  at:=y/8
  for x:=0;x<w;x++{
   v:=binary.LittleEndian.Uint32(row[x*4:])
   // Reject alpha before checking the sampled background.
   if v>>24!=255{return nil,false}
   if v==bg{
    background[at]|=bit
   }else if v!=previous{
    changes[at]|=bit
    b=append(b,byte(v)-byte(previous),byte(v>>8)-byte(previous>>8),byte(v>>16)-byte(previous>>16))
    previous=v
   }
   at+=col
  }
 }
 return b,true
}

// Both masks in the v161 layout use complete column coordinates.
// The encoder keeps a reusable scratch slice and never edits the
// input mask. A column's marker is 1 for a literal, 0 for a repeat.
func(f *inkWriter)packMasks(raw []byte,w,h int)[]byte{
 col:=h/8
 b:=append(f.packedMasks[:0],raw[:3]...)
 for part:=0;part<2;part++{
  start:=3+part*w*col
  for x:=0;x<w;x++{
   at:=start+x*col
   if x>0&&bytes.Equal(raw[at:at+col],raw[at-col:at]){
    b=append(b,0)
   }else{
    b=append(b,1)
    b=append(b,raw[at:at+col]...)
   }
  }
 }
 f.packedMasks=b
 return b
}

// Expand only the masks. The remaining color stream can be decoded
// in the same buffer. Reject invalid markers, missing first literals,
// and truncated columns before touching the caller's output.
func unpackInkMasks(p []byte,w,h int)([]byte,[]byte,bool){
 return unpackInkMasksInto(p,nil,w,h)
}
func unpackInkMasksInto(p,mask []byte,w,h int)([]byte,[]byte,bool){
 if len(p)<3||w<2||w>3840||h<8||h>3840||h%8!=0||w*h>1500000{return nil,nil,false}
 col:=h/8
 size:=3+2*w*col
 if cap(mask)<size{mask=make([]byte,size)}else{mask=mask[:size]}
 copy(mask[:3],p[:3])
 pos:=3
 for part:=0;part<2;part++{
  base:=3+part*w*col
  for x:=0;x<w;x++{
   if pos>=len(p){return nil,nil,false}
   at:=base+x*col
   code:=p[pos];pos++
   switch code{
   case 0:
    if x==0{return nil,nil,false}
    copy(mask[at:at+col],mask[at-col:at])
   case 1:
    if len(p)-pos<col{return nil,nil,false}
    copy(mask[at:at+col],p[pos:pos+col]);pos+=col
   default:return nil,nil,false
   }
  }
 }
 return mask,p[pos:],true
}

// A native decoder processes multiple strips per frame. Reuse its
// bounded scratch and DEFLATE reader, clearing the input packet
// reference before returning the scratch to a concurrent-safe pool.
type inkDecodeScratch struct{
 input bytes.Reader
 z io.ReadCloser
 raw,masks []byte
}
var inkDecodePool=sync.Pool{New:func()any{return &inkDecodeScratch{}}}
func(s *inkDecodeScratch)open(data []byte)(e error){
 s.input.Reset(data)
 if s.z==nil{
  s.z,e=zlib.NewReader(&s.input)
 }else if e=s.z.(zlib.Resetter).Reset(&s.input,nil);e!=nil{
  // A malformed stream can leave the reader in a failed reset.
  // Discard it rather than carrying it into a subsequent frame.
  s.z=nil
 }
 return
}
func(s *inkDecodeScratch)release(){
 if s.z!=nil{s.z.Close()}
 s.input.Reset(nil)
 // A single unusually large 4K strip must not leave several megabytes
 // cached after the session. Normal HD strips fit these scratch limits.
 if cap(s.raw)>512*1024{s.raw=nil}
 if cap(s.masks)>512*1024{s.masks=nil}
 inkDecodePool.Put(s)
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
 columns:=header&(1<<30)!=0
 if columns&&binary.BigEndian.Uint16(data)==0{return false}
 compact:=header&(1<<29)!=0
 size:=int(header&0x1fffffff)
 if size>at+2*n{return false}
 if compact{
  if !columns||h%8!=0||size<3+2*w+2*(h/8){return false}
 }else if size<at||(size-at)%3!=0{return false}
 scratch:=inkDecodePool.Get().(*inkDecodeScratch)
 defer scratch.release()
 if e:=scratch.open(data[10:]);e!=nil{return false}
 if cap(scratch.raw)<size{scratch.raw=make([]byte,size)}else{scratch.raw=scratch.raw[:size]}
 b:=scratch.raw
 if _,e:=io.ReadFull(scratch.z,b);e!=nil{return false}
 var extra [1]byte
 if m,e:=scratch.z.Read(extra[:]);m!=0||e!=io.EOF||scratch.input.Len()!=0{return false}
 var masks,colors []byte
 if compact{
  var ok bool
  masks,colors,ok=unpackInkMasksInto(b,scratch.masks,w,h)
  if !ok||len(colors)>2*n||len(colors)%3!=0{return false}
  scratch.masks=masks
 }else{masks,colors=b[:at],b[at:]}
 if planar{
  count:=len(colors)/3
  if count<16384||binary.BigEndian.Uint16(data)==0{return false}
  // dst is at least 4*n bytes. Use it as temporary storage before
  // constructing RGBA to avoid a second allocation in the decoder.
  for i:=0;i<count;i++{
   dst[i*3],dst[i*3+1],dst[i*3+2]=colors[i],colors[count+i],colors[2*count+i]
  }
  copy(colors,dst[:3*count])
 }
 if columns&&h%8==0{
  return decodeColumnInk(masks,colors,dst,w,h)
 }
 used:=0
 bg:=uint32(masks[0])|uint32(masks[1])<<8|uint32(masks[2])<<16|0xff000000
 rgb:=uint32(0xff000000)
 var r,g,blue byte
 k,bit:=0,0
 for j:=0;j<n;j++{
  p:=dst[j*4:][:4]
  index,change:=j,k
  if columns{
   index=bit
   change=index
   bit+=h
   if bit>=n{bit-=n-1}
  }
  if masks[3+index/8]&(1<<uint(index%8))!=0{
   binary.LittleEndian.PutUint32(p,bg)
   continue
  }
  if masks[3+mask+change/8]&(1<<uint(change%8))!=0{
   if used+3>len(colors){return false}
   r+=colors[used];g+=colors[used+1];blue+=colors[used+2]
   used+=3
   rgb=uint32(r)|uint32(g)<<8|uint32(blue)<<16|0xff000000
  }
  k++
  binary.LittleEndian.PutUint32(p,rgb)
 }
 return used==len(colors)
}

// The byte-aligned path avoids bit-coordinate divisions and wrapping
// for every decoded pixel. RGBA writes still follow the original
// row-major order, so this is compatible with all v161/v162 packets.
func decodeColumnInk(masks,colors,dst []byte,w,h int)bool{
 col:=h/8
 mask:=w*col
 background,changes:=masks[3:3+mask],masks[3+mask:]
 bg:=uint32(masks[0])|uint32(masks[1])<<8|uint32(masks[2])<<16|0xff000000
 rgb:=uint32(0xff000000)
 var r,g,b byte
 used:=0
 for y:=0;y<h;y++{
  row:=dst[y*w*4:(y+1)*w*4]
  bit:=byte(1<<uint(y&7))
  at:=y/8
  for x:=0;x<w;x++{
   value:=rgb
   if background[at]&bit!=0{
    value=bg
   }else if changes[at]&bit!=0{
    if len(colors)-used<3{return false}
    r+=colors[used];g+=colors[used+1];b+=colors[used+2]
    used+=3
    rgb=uint32(r)|uint32(g)<<8|uint32(b)<<16|0xff000000
    value=rgb
   }
   binary.LittleEndian.PutUint32(row[x*4:],value)
   at+=col
  }
 }
 return used==len(colors)
}

func(r *relayWriter)encodeBand(img *image.RGBA,p video,y,rows int)encodedBand{
 f:=p.bands
 r.ink.planar=f.planar
 r.ink.vertical=f.vertical
 r.ink.fastMasks=f.fastMasks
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
