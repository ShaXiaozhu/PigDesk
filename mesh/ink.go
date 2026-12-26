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
 singleRows bool // retain one-row processing for differential benchmarks
 scalarColumns,scalarLead bool // force general mask paths in paired tests
 packedMasks []byte
 planes []byte
 raw []byte
 out bytes.Buffer
 z,tail *zlib.Writer
}
func inkBackground(src []byte) (uint32,bool,bool){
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
 return best,total>0&&count*6>=total,count*2>=total
}
func(f *inkWriter)encode(src []byte,w,h,y int)[]byte{
 return f.encodeRuns(src,w,h,y,w%8==0)
}

// Aligned column masks have one byte per eight rows per column.
// Start with opaque paper everywhere. A matching 32-byte run needs
// no scattered writes. Only foreground pixels clear paper bits and
// advance RGB state, in the same row order as the general encoder.
// The sampling heuristic only selects a loop. All pixels are checked.
func paperColumns(src,b []byte,w,h int,bg uint32,repeat bool)[]byte{
 if bg>>24!=255{return nil}
 pitch:=h/8
 mask:=w*pitch
 paper,changes:=b[3:3+mask],b[3+mask:]
 for i:=0;i<len(paper);i+=8{binary.LittleEndian.PutUint64(paper[i:],^uint64(0))}
 clear(changes)
 bgPair:=uint64(bg)|uint64(bg)<<32
 prev:=uint32(0xff000000)
 for row:=0;row<h;{
  at:=row/8
  line:=src[row*w*4:(row+1)*w*4]
  // The first occurrence can have a different initial foreground color.
  // Only fold rows after proving that the previous one was identical.
  // Its last foreground pixel then seeds every copy, even across paper.
  // Keep a run in one vertical mask byte and compare the entire RGBA row.
  end:=row+1
  limit:=(at+1)*8
  if repeat&&row>0&&end<limit&&bytes.Equal(line,src[(row-1)*w*4:row*w*4]){
   for end<limit&&bytes.Equal(line,src[end*w*4:(end+1)*w*4]){end++}
  }
  flag:=byte((1<<uint(end-row))-1)<<uint(row%8)
  start:=len(b)
  for x:=0;x<w;x+=8{
   block:=line[x*4:x*4+32]
   pair:=binary.LittleEndian.Uint64(block)
   solid:=uint32(pair)==uint32(pair>>32)&&pair==binary.LittleEndian.Uint64(block[8:])&&
       pair==binary.LittleEndian.Uint64(block[16:])&&pair==binary.LittleEndian.Uint64(block[24:])
   if solid&&pair==bgPair{at+=8*pitch;continue}
   if solid{
    color:=uint32(pair)
    if color>>24!=255{return nil}
    if color!=prev{
     changes[at]|=flag
     b=append(b,byte(color)-byte(prev),byte(color>>8)-byte(prev>>8),byte(color>>16)-byte(prev>>16))
     prev=color
    }
    for j:=0;j<8;j++{paper[at]&^=flag;at+=pitch}
    continue
   }
   for j:=0;j<32;j+=4{
    color:=binary.LittleEndian.Uint32(block[j:])
    if color!=bg{
     if color>>24!=255{return nil}
     paper[at]&^=flag
     if color!=prev{
      changes[at]|=flag
      b=append(b,byte(color)-byte(prev),byte(color>>8)-byte(prev>>8),byte(color>>16)-byte(prev>>16))
      prev=color
     }
    }
    at+=pitch
   }
  }
  // The preallocated output holds one delta per pixel at most. Preserve
  // row-major delta order before any optional planar rearrangement.
  if end>row+1&&len(b)>start{
   deltas:=b[start:]
   for r:=row+1;r<end;r++{b=append(b,deltas...)}
  }
  row=end
 }
 return b
}

// Lead strips use row-major paper bits but number color changes by
// foreground pixel. Aligned gradients often repeat in pairs even when
// all eight pixels are not identical. Compare the full RGBA words before
// skipping any duplicates. The encoder reserves room for every delta.
func leadRowMasks(src,b []byte,bg uint32)[]byte{
 mask:=len(src)/32
 paper,changes:=b[3:3+mask],b[3+mask:]
 clear(changes)
 prev:=uint32(0xff000000)
 k:=0
 for i:=range paper{
  block:=src[i*32:i*32+32]
  a:=binary.LittleEndian.Uint64(block)
  c:=binary.LittleEndian.Uint64(block[8:])
  d:=binary.LittleEndian.Uint64(block[16:])
  e:=binary.LittleEndian.Uint64(block[24:])
  step,bits:=1,byte(1)
  if uint32((a^a>>32)|(c^c>>32)|(d^d>>32)|(e^e>>32))==0{
   step,bits=2,3
   if a==c&&a==d&&a==e{step,bits=8,255}
  }
  var row byte
  for j:=0;j<8;j+=step{
   color:=binary.LittleEndian.Uint32(block[j*4:])
   if color>>24!=255{return nil}
   if color==bg{row|=bits<<uint(j);continue}
   if color!=prev{
    changes[k/8]|=1<<uint(k%8)
    b=append(b,byte(color)-byte(prev),byte(color>>8)-byte(prev>>8),byte(color>>16)-byte(prev>>16))
    prev=color
   }
   k+=step
  }
  paper[i]=row
 }
 return b
}

// Mixed toolbar and window strips can contain large identical runs.
// Sample only to pick a traversal. All reused bytes are checked again.
func repeatedInkRows(src []byte,w,h int)bool{
 stride:=w*4
 for row:=1;row<h-1;row+=8{
  a:=row*stride
  if bytes.Equal(src[a-stride:a],src[a:a+stride])&&bytes.Equal(src[a:a+stride],src[a+stride:a+2*stride]){return true}
 }
 return false
}

func(f *inkWriter)encodeRuns(src []byte,w,h,y int,grouped bool)[]byte{
 n:=w*h
 if n<4096||n>1500000||len(src)!=4*n{return nil}
 bg,ok,paperHeavy:=inkBackground(src)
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
 binary.LittleEndian.PutUint32(b,bg&0xffffff)
 if y==0&&f.fastMasks&&grouped&&w%8==0&&n>=32768&&!paperHeavy&&!f.scalarLead{
  b=leadRowMasks(src,b,bg)
  if b==nil{return nil}
 }else if columns&&grouped&&w%8==0&&h%8==0&&!f.scalarColumns&&
    (paperHeavy||f.fastMasks&&!f.singleRows&&repeatedInkRows(src,w,h)){
  b=paperColumns(src,b,w,h,bg,f.fastMasks&&!f.singleRows)
  if b==nil{return nil}
 }else{
 clear(b[3:])
 var r,g,blue byte
 k,bit:=0,0
 for j:=0;j<n;j++{
  // Aligned groups never cross a row. Check every byte, including
  // alpha. A flat run needs at most one delta and one change bit.
  if grouped && j%8==0 {
   block:=src[j*4:j*4+32]
   pair:=binary.LittleEndian.Uint64(block)
   color:=uint32(pair)
   if color==uint32(pair>>32) && pair==binary.LittleEndian.Uint64(block[8:]) &&
      pair==binary.LittleEndian.Uint64(block[16:]) && pair==binary.LittleEndian.Uint64(block[24:]) {
    if color>>24!=255{return nil}
    if color==bg {
     if columns {
      for offset:=bit;offset<bit+8*h;offset+=h {
       b[3+offset/8]|=1<<uint(offset%8)
      }
     }else{b[3+j/8]=255}
    }else{
     red,green,nextBlue:=byte(color),byte(color>>8),byte(color>>16)
     if red!=r||green!=g||nextBlue!=blue{
      change:=k
      if columns{change=bit}
      b[3+mask+change/8]|=1<<uint(change%8)
      b=append(b,red-r,green-g,nextBlue-blue)
      r,g,blue=red,green,nextBlue
     }
     k+=8
    }
    if columns{
     bit+=8*h
     if bit>=n{bit-=n-1}
    }
    j+=7
    continue
   }
  }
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
 return decodeInk(data,dst,true)
}

func decodeInk(data,dst []byte,grouped bool)bool{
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
 count:=len(colors)/3
 if planar&&(count<16384||binary.BigEndian.Uint16(data)==0){return false}
 if grouped&&!columns&&!planar&&n%8==0{
  return decodeInkRowGroups(masks,colors,dst,mask)
 }
 if grouped&&columns&&w%8==0&&h%8==0&&n>=64*1024{
  return decodeInkColumnGroups(masks,colors,dst,w,h,planar)
 }
 if planar{
  return decodeInkPlanes(masks,colors,dst,w,h,columns,count,mask)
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

// Transpose one eight-by-eight tile of bits. The low byte starts as the
// first column and ends as the first row. Color deltas stay in wire order.
func transposeInkMask(tile uint64) uint64 {
 exchange := (tile ^ (tile >> 7)) & 0x00aa00aa00aa00aa
 tile ^= exchange ^ (exchange << 7)
 exchange = (tile ^ (tile >> 14)) & 0x0000cccc0000cccc
 tile ^= exchange ^ (exchange << 14)
 exchange = (tile ^ (tile >> 28)) & 0x00000000f0f0f0f0
 return tile ^ exchange ^ (exchange << 28)
}

func gatherInkRows(rows, columns []byte, start, stride, rowBytes int) {
 for x := 0; x < rowBytes; x++ {
  i := start + x*8*stride
  c := columns[i:i+7*stride+1]
  tile := uint64(c[0]) | uint64(c[stride])<<8 | uint64(c[2*stride])<<16 | uint64(c[3*stride])<<24 |
   uint64(c[4*stride])<<32 | uint64(c[5*stride])<<40 | uint64(c[6*stride])<<48 | uint64(c[7*stride])<<56
  tile = transposeInkMask(tile)
  for y := 0; y < 8; y++ {
   rows[x+y*rowBytes] = byte(tile)
   tile >>= 8
  }
 }
}

func fillInkPixels8(pixels []byte, color uint32) {
 pair := uint64(color) | uint64(color)<<32
 binary.LittleEndian.PutUint64(pixels[0:8], pair)
 binary.LittleEndian.PutUint64(pixels[8:16], pair)
 binary.LittleEndian.PutUint64(pixels[16:24], pair)
 binary.LittleEndian.PutUint64(pixels[24:32], pair)
}

// Row-major lead strips and atlas packets use a dense change mask:
// only a foreground pixel consumes one bit from that mask. Gather its
// next eight bits across a possible byte boundary, then expand a flat
// group with four stores. Paper pixels do not advance the color stream.
func decodeInkRowGroups(masks, colors, dst []byte, mask int) bool {
 backgrounds, changes := masks[3:3+mask], masks[3+mask:]
 bg := binary.LittleEndian.Uint32(masks[:4]) | 0xff000000
 rgb := uint32(0xff000000)
 var r, g, b byte
 used, k := 0, 0
 for j, paper := range backgrounds {
  pixels := dst[j*32:(j+1)*32]
  if paper == 0xff {
   fillInkPixels8(pixels, bg)
   continue
  }
  at, offset := k/8, uint(k%8)
  changed := changes[at] >> offset
  if offset != 0 && at+1 < mask {
   changed |= changes[at+1] << (8-offset)
  }
  if paper == 0 && changed <= 1 {
   if changed == 1 {
    if used+3 > len(colors) { return false }
    r,g,b = r+colors[used],g+colors[used+1],b+colors[used+2]
    used += 3
    rgb = uint32(r) | uint32(g)<<8 | uint32(b)<<16 | 0xff000000
   }
   fillInkPixels8(pixels, rgb)
   k += 8
   continue
  }
  for x:=0; x<8; x++ {
   value := bg
   if paper&1 == 0 {
    if changed&1 != 0 {
     if used+3 > len(colors) { return false }
     r,g,b = r+colors[used],g+colors[used+1],b+colors[used+2]
     used += 3
     rgb = uint32(r) | uint32(g)<<8 | uint32(b)<<16 | 0xff000000
    }
    changed >>= 1
    k++
    value = rgb
   }
   binary.LittleEndian.PutUint32(pixels[x*4:x*4+4],value)
   paper >>= 1
  }
 }
 return used == len(colors)
}

// Decode both aligned column formats in eight-row groups, with only two
// row-group buffers. Long runs of paper or unchanged color take four
// contiguous writes per eight pixels. Mixed groups read the same delta
// triplets in the same order as the general reader.
func decodeInkColumnGroups(masks, colors, dst []byte, width, height int, planar bool) bool {
 stride, rowBytes := height/8, width/8
 maskSize := width * stride
 backgrounds, changes := masks[3:3+maskSize], masks[3+maskSize:]
 const maxWidth = 3840
 var scratch [2 * maxWidth]byte
 bgRows, changeRows := scratch[:width], scratch[width:2*width]
 bg := uint32(masks[0]) | uint32(masks[1])<<8 | uint32(masks[2])<<16 | 0xff000000
 rgb := uint32(0xff000000)
 var r, g, b byte
 used, count := 0, len(colors)/3
 greenOffset, blueOffset := count, 2*count
 for y := 0; y < stride; y++ {
  gatherInkRows(bgRows, backgrounds, y, stride, rowBytes)
  gatherInkRows(changeRows, changes, y, stride, rowBytes)
  rows := dst[y*width*32 : (y+1)*width*32]
  for group, paper := range bgRows {
   pixels := rows[group*32 : (group+1)*32]
   if paper == 0xff {
    fillInkPixels8(pixels, bg)
    continue
   }
   changed := changeRows[group] &^ paper
   if paper|changed == 0 {
    fillInkPixels8(pixels, rgb)
    continue
   }
   for x := 0; x < 8; x++ {
    value := bg
    if paper&1 == 0 {
     if changed&1 != 0 {
      if used >= count {
       return false
      }
      if planar {
       r += colors[used]
       g += colors[greenOffset+used]
       b += colors[blueOffset+used]
      } else {
       delta := colors[3*used : 3*used+3]
       r, g, b = r+delta[0], g+delta[1], b+delta[2]
      }
      used++
      rgb = uint32(r) | uint32(g)<<8 | uint32(b)<<16 | 0xff000000
     }
     value = rgb
    }
    binary.LittleEndian.PutUint32(pixels[x*4:x*4+4], value)
    paper >>= 1
    changed >>= 1
   }
  }
 }
 return used == count
}

// Read the negotiated planar RGB delta streams directly. The original
// row-major mask traversal is unchanged. This avoids materializing an
// interleaved RGB stream in dst and copying it back before pixel decode.
func decodeInkPlanes(masks,colors,dst []byte,w,h int,columns bool,count,mask int)bool{
 red,green,bluePlane:=colors[:count],colors[count:2*count],colors[2*count:]
 n:=w*h
 used:=0
 bg:=uint32(masks[0])|uint32(masks[1])<<8|uint32(masks[2])<<16|0xff000000
 rgb:=uint32(0xff000000)
 var r,g,b byte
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
   if used>=count{return false}
   r+=red[used];g+=green[used];b+=bluePlane[used]
   used++
   rgb=uint32(r)|uint32(g)<<8|uint32(b)<<16|0xff000000
  }
  k++
  binary.LittleEndian.PutUint32(p,rgb)
 }
 return used==count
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
  // Reuse the exact comparison here. Falling through would sample the
  // strip and then scan it a second time before sending the same marker.
  if clean && bytes.Equal(src,f.prior[lo:hi]){
   height:=end-y
   return encodedBand{end:end,kind:15,data:[]byte{byte(y>>8),byte(y),byte(height>>8),byte(height)},started:start,finished:time.Now()}
  }
  if len(src)<=1536*1024{
   if kind,data:=r.history.lookup(src,y,p.width,p.quality);kind!=0{
    return encodedBand{end:end,kind:kind,data:data,started:start,finished:time.Now()}
   }
   b:=r.freshBand(img,p,y,rows)
   b.historyPixels,b.historyY=src,y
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
