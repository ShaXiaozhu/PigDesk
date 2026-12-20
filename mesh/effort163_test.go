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

func decodeInkPlaneTrial163(data,dst []byte)bool{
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
  return decodeInkPlanes163(masks,colors,dst,w,h,columns,count,mask)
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

// Independent test-only candidate. Read each planar delta directly,
// preserving the v162 row-major traversal and all length checks.
func decodeInkPlanes163(masks,colors,dst []byte,w,h int,columns bool,count,mask int)bool{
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

// Same fixture, first strip compression, packet framing and exact decoder
// at all three DEFLATE levels. Only later strips vary. A high level uses
// fewer bytes but additional CPU. This is not a resolution/quality knob.
func trialWriter163(level int)*relayWriter{
 r:=&relayWriter{spare:&relayWriter{}}
 for _,lane:=range []*relayWriter{r,r.spare}{
  lane.ink.tail,_=zlib.NewWriterLevel(&lane.ink.out,level)
 }
 return r
}
func trialEmit163(t *testing.T,w *relayWriter,sink *wireSink,p video){
 sink.payload.Reset()
 p.bands.encode=0
 size,err:=w.bands(sink,&videoWriter{},p)
 if err!=nil||size!=sink.payload.Len(){t.Fatal("production encode",size,err)}
}

// Finite aggregate timing blocks avoid coarse Windows CI clocks.
// Simulate both 4 and 80 Mbps serialization with a reproducible
// CPU-plus-wire estimate (no propagation, no network jitter, no
// encoding/network overlap). This estimate is not a measured RTT or
// physical display time.
func TestInkEffort163(t *testing.T){
 levels:=[3]int{6,3,zlib.BestSpeed}
 const blocks=5
 const reps=12
 for scene,frames:=range split163Fixture(){
  var sinks [3]wireSink
  var writers [3]*relayWriter
  for k,level:=range levels{writers[k]=trialWriter163(level)}
  dst:=make([]byte,1920*1080*4)
  run:=func(k,phase int)int{
   p:=frames[phase]
   trialEmit163(t,writers[k],&sinks[k],p)
   if !decodeFullCodec163(sinks[k].payload.Bytes(),dst,DecodeInk)||!bytes.Equal(dst,p.bands.pixels){t.Fatal("exact pixels",scene,levels[k],phase)}
   return sinks[k].payload.Len()
  }
  for k:=range levels{for phase:=0;phase<2;phase++{run(k,phase)}}
  var timing [3][]int64
  var avgBytes [3]int64
  for i:=0;i<blocks;i++{
   for j:=0;j<3;j++{
    k:=(i+j)%3
    st:=time.Now()
    total:=int64(0)
    for r:=0;r<reps;r++{total+=int64(run(k,(r+i)%2))}
    us:=time.Since(st).Microseconds()
    if us<=0{t.Fatal("invalid aggregate clock")}
    timing[k]=append(timing[k],us)
    avgBytes[k]+=total
   }
  }
  for k,level:=range levels{
   sort.Slice(timing[k],func(i,j int)bool{return timing[k][i]<timing[k][j]})
   cpu:=timing[k][blocks/2]/reps
   n:=avgBytes[k]/(blocks*reps)
   slow:=cpu+2*n // 4 Mbps = 2 us per byte
   fast:=cpu+n/10 // 80 Mbps = 0.1 us per byte
   t.Logf("effort163 scene=%d level=%d blocksUs=%v reps=%d bytes=%d cpuMedianUs=%d serial4MbpsEstimateUs=%d serial80MbpsEstimateUs=%d",scene,level,timing[k],reps,n,cpu,slow,fast)
  }
 }
}

// Evaluate the isolated planar delta candidate against the currently
// pooled decoder on identical encoded frames. It stays test-only until
// CI confirms a real speedup on both the reference and alternate scene.
func TestInkPlane163(t *testing.T){
 const blocks=7
 const reps=40
 for scene,frames:=range split163Fixture(){
  var sink wireSink
  w:=trialWriter163(6)
  trialEmit163(t,w,&sink,frames[0])
  payload:=sink.payload.Bytes()
  dst:=make([]byte,len(frames[0].bands.pixels))
  decoders:=[2]func([]byte,[]byte)bool{DecodeInk,decodeInkPlaneTrial163}
  run:=func(k int){
   if !decodeFullCodec163(payload,dst,decoders[k])||!bytes.Equal(dst,frames[0].bands.pixels){t.Fatal("exact pixels",scene,k)}
  }
  for k:=range decoders{run(k)}
  var timing [2][]int64
  for i:=0;i<blocks;i++{
   for j:=0;j<2;j++{
    k:=(i+j)%2
    st:=time.Now()
    for r:=0;r<reps;r++{run(k)}
    us:=time.Since(st).Microseconds()
    if us<=0{t.Fatal("invalid aggregate clock")}
    timing[k]=append(timing[k],us)
   }
  }
  for k:=range timing{sort.Slice(timing[k],func(i,j int)bool{return timing[k][i]<timing[k][j]})}
  t.Logf("plane163 scene=%d reps=%d pooledBlocksUs=%v directPlaneBlocksUs=%v pooledMedianUs=%d directPlaneMedianUs=%d",scene,reps,timing[0],timing[1],timing[0][blocks/2]/reps,timing[1][blocks/2]/reps)
 }
}
