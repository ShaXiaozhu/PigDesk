package mesh

import(
 "bytes"
 "compress/zlib"
 "encoding/binary"
 "io"
 "sort"
 "testing"
 "time"
)

// Keep the original v162 decoder here for same-process A/B tests only.
// Production encoding is restored to the exact v162 loop; this compares
// the remaining scratch/inflater pooling change against its baseline.
func decodeInkUnpooled162(data,dst []byte)bool{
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
 input:=bytes.NewReader(data[10:])
 z,e:=zlib.NewReader(input)
 if e!=nil{return false}
 defer z.Close()
 b:=make([]byte,size)
 if _,e=io.ReadFull(z,b);e!=nil{return false}
 var extra [1]byte
 if m,e:=z.Read(extra[:]);m!=0||e!=io.EOF||input.Len()!=0{return false}
 var masks,colors []byte
 if compact{
  var ok bool
  masks,colors,ok=unpackInkMasks(b,w,h)
  if !ok||len(colors)>2*n||len(colors)%3!=0{return false}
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


func decodeFullCodec163(payload,dst []byte,decode func([]byte,[]byte)bool)bool{
 const w,height=1920,1080
 y:=0
 for len(payload)>0{
  if len(payload)<4{return false}
  kind:=payload[0]
  size:=int(payload[1])*65536+int(payload[2])*256+int(payload[3])
  payload=payload[4:]
  if size<4||len(payload)<size{return false}
  data:=payload[:size]
  payload=payload[size:]
  if kind==20{
   if len(data)<11{return false}
   row,h:=int(binary.BigEndian.Uint16(data)),int(binary.BigEndian.Uint16(data[4:]))
   if int(binary.BigEndian.Uint16(data[2:]))!=w||y!=row||h<=0||y+h>height{return false}
   if !decode(data,dst[y*w*4:(y+h)*w*4]){return false}
   y+=h
  }else if kind==12||kind==13&&data[0]==12{
   // The window fixture sometimes chooses ordinary PNG instead of Ink.
   // Use the same exact-PNG decoder and geometry checks as the split
   // lab in both A/B modes. Never accept JPEG or dependent strip kinds.
   h,err:=splitDecodeStrip(kind,data,dst,y,w,height)
   if err!=nil{return false}
   y+=h
  }else{return false}
 }
 return y==height
}

// Aggregate long, paired intervals before dividing by iteration count.
// On Windows hosted runners per-strip time.Now measurements can round
// to zero. Both modes run the production encoder, decode a full frame
// to the same destination and verify every pixel. Neither covers the
// network, screen capture, graphics upload or actual display.
func TestColumnWork163(t *testing.T){
 p:=editorVideo()
 p.bands.ink,p.bands.force,p.bands.lead,p.bands.planar,p.bands.vertical,p.bands.fastMasks=true,true,true,true,true,true
 var writer relayWriter
 var sink wireSink
 dst:=make([]byte,len(p.bands.pixels))
 emit:=func(){
  sink.payload.Reset()
  p.bands.encode=0
  size,err:=writer.bands(&sink,&videoWriter{},p)
  if err!=nil||size!=sink.payload.Len(){t.Fatal("production encode",size,err)}
 }
 decoders:=[2]func([]byte,[]byte)bool{decodeInkUnpooled162,DecodeInk}
 run:=func(mode int,encode bool){
  if encode{emit()}
  if !decodeFullCodec163(sink.payload.Bytes(),dst,decoders[mode])||!bytes.Equal(dst,p.bands.pixels){
   t.Fatal("full exact decode",mode)
  }
 }
 emit()
 for k:=0;k<2;k++{for i:=0;i<3;i++{run(k,true)}}
 const blocks=7
 for _,encode:=range []bool{false,true}{
  reps:=50
  if encode{reps=16}
  var timings [2][]int64
  for i:=0;i<blocks;i++{
   for j:=0;j<2;j++{
    k:=(i+j)%2
    st:=time.Now()
    for n:=0;n<reps;n++{run(k,encode)}
    elapsed:=time.Since(st).Microseconds()
    if elapsed<=0{t.Fatal("invalid aggregate clock")}
    timings[k]=append(timings[k],elapsed)
   }
  }
  for k:=0;k<2;k++{sort.Slice(timings[k],func(i,j int)bool{return timings[k][i]<timings[k][j]})}
  t.Logf("codec163 paired blocks fullEncodeDecode=%t reps=%d oldBlockUs=%v pooledBlockUs=%v oldMedianFrameUs=%d pooledMedianFrameUs=%d",
   encode,reps,timings[0],timings[1],timings[0][blocks/2]/int64(reps),timings[1][blocks/2]/int64(reps))
 }
 for k,decoder:=range decoders{
  allocs:=testing.AllocsPerRun(10,func(){
   if !decodeFullCodec163(sink.payload.Bytes(),dst,decoder){panic("decode")}
  })
  t.Logf("codec163 frame allocation count mode=%d allocs=%v",k,allocs)
 }
}

// The reusable inflater/mask buffers must produce the same exact pixels
// after truncated, invalid and different-sized inputs from other sessions.
func TestInkDecodeScratch163(t *testing.T){
 const w,h=128,64
 exact:=bytes.Repeat([]byte{8,20,30,255},w*h)
 for x:=0;x<w;x+=5{
  for y:=0;y<h;y++{
   i:=(y*w+x)*4
   exact[i]=byte(x+y)
   exact[i+1]=byte(x)
  }
 }
 wr:=inkWriter{planar:true,vertical:true,fastMasks:true}
 valid:=bytes.Clone(wr.encode(exact,w,h,128))
 if len(valid)<11{t.Fatal("test sample")}
 broken:=bytes.Clone(valid)
 broken[10]=0
 t.Run("concurrent",func(t *testing.T){
  for i:=0;i<5;i++{
   t.Run("parallel",func(t *testing.T){
    t.Parallel()
    dst:=make([]byte,len(exact))
    for j:=0;j<12;j++{
     if DecodeInk(broken,dst)||DecodeInk(valid[:len(valid)-1],dst){t.Fatal("malformed")}
     if !DecodeInk(valid,dst)||!bytes.Equal(exact,dst){t.Fatal("decode after malformed")}
    }
   })
  }
 })
 dst:=make([]byte,len(exact))
 t.Logf("decode163 reusable scratch allocs per strip %.2f",testing.AllocsPerRun(10,func(){if !DecodeInk(valid,dst){panic("decode")}}))
}

// A genuine dense planar strip must decode to exactly the baseline pixels.
// Recompress malformed raw plane lengths so the zlib checksum is valid:
// the direct planar loop itself must reject too few or too many deltas.
func TestInkPlanarDecode163(t *testing.T){
 const w,h=1920,144
 fixture:=editorFixture()
 src:=fixture.Pix[432*w*4:576*w*4]
 wr:=inkWriter{planar:true,vertical:true,fastMasks:true}
 data:=bytes.Clone(wr.encode(src,w,h,432))
 if len(data)<11||data[6]&128==0{t.Fatal("expected production planar strip")}
 dst:=make([]byte,len(src))
 if !DecodeInk(data,dst)||!bytes.Equal(dst,src)||!decodeInkUnpooled162(data,dst)||!bytes.Equal(dst,src){
  t.Fatal("planar pixel mismatch")
 }
 z,err:=zlib.NewReader(bytes.NewReader(data[10:]))
 if err!=nil{t.Fatal(err)}
 raw,err:=io.ReadAll(z)
 z.Close()
 if err!=nil{t.Fatal(err)}
 for _,b:=range [][]byte{raw[:len(raw)-3],append(bytes.Clone(raw),0,0,0)}{
  var bad bytes.Buffer
  header:=bytes.Clone(data[:10])
  flags:=binary.BigEndian.Uint32(header[6:])&0xe0000000
  binary.BigEndian.PutUint32(header[6:],flags|uint32(len(b)))
  bad.Write(header)
  out:=zlib.NewWriter(&bad)
  if _,err=out.Write(b);err!=nil{t.Fatal(err)}
  if err=out.Close();err!=nil{t.Fatal(err)}
  if DecodeInk(bad.Bytes(),dst){t.Fatal("invalid planar delta count accepted")}
 }
}
