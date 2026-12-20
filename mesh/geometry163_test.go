package mesh

import (
 "bytes"
 "encoding/binary"
 "fmt"
 "image"
 "runtime"
 "sort"
 "sync"
 "testing"
 "time"
)

// Experimental scheduler for independent forced full frames ONLY. Existing
// reference, dirty-bit, revisit and incremental geometry stay untouched.
// Every lane owns its codec buffers through the ordered synchronous write.
// No external network, Windows capture, Flutter rendering or display here.
type geometryMode163 struct{
 name string
 lanes,first,second,tail int
 production bool
}
type geometryStrip163 struct{y,h int}
func (m geometryMode163) layout(height int)[]geometryStrip163{
 var all []geometryStrip163
 for y:=0;y<height;{
  h:=m.tail
  if len(all)==0{h=m.first}else if len(all)==1{h=m.second}
  h=min(h,height-y)
  if height-y-h<16{h=height-y}
  all=append(all,geometryStrip163{y,h});y+=h
 }
 return all
}
type geometrySink163 struct{
 wireSink
 start time.Time
 first time.Duration
}
func(s *geometrySink163)Write(b []byte)(int,error){
 if s.calls==0{s.first=time.Since(s.start)}
 return s.wireSink.Write(b)
}
type geometryWriter163 struct{
 mode geometryMode163
 base relayWriter
 lanes []*relayWriter
}
func(w *geometryWriter163)emit(p video,sink *geometrySink163)(int,error){
 if p.bands==nil||!p.bands.force||p.bands.reuse||p.bands.revisit||p.bands.stale!=nil||p.width!=1920||p.height!=1080{return 0,fmt.Errorf("invalid forced fixture")}
 m:=w.mode
 wire:=&videoWriter{}
 if m.production{return w.base.bands(sink,wire,p)}
 layout:=m.layout(p.height)
 if m.lanes<2||len(layout)<m.lanes{return 0,fmt.Errorf("invalid experiment geometry")}
 if len(w.lanes)==0{w.lanes=make([]*relayWriter,m.lanes);for i:=range w.lanes{w.lanes[i]=&relayWriter{}}}
 img:=&image.RGBA{Pix:p.bands.pixels,Stride:p.width*4,Rect:image.Rect(0,0,p.width,p.height)}
 ready:=make([]chan encodedBand,m.lanes)
 for i:=range ready{ready[i]=make(chan encodedBand,1)}
 var workers sync.WaitGroup
 // Safe on errors: each active worker has a separate buffered channel,
 // and a lane is only relaunched after consuming and writing its result.
 defer workers.Wait()
 launch:=func(index int){
  if index>=len(layout){return}
  lane:=index%m.lanes
  strip:=layout[index]
  workers.Add(1)
  go func(){defer workers.Done();ready[lane]<-w.lanes[lane].encodeBand(img,p,strip.y,strip.h)}()
 }
 write:=func(index int,b encodedBand)error{
  if b.err!=nil{return b.err}
  strip:=layout[index]
  if b.end!=strip.y+strip.h{return fmt.Errorf("strip range changed: %d",index)}
  return w.base.sendBand(sink,wire,b.kind,b.data)
 }
 // Preserve lead protection in the production two-lane scheduler: at most
 // one speculative tail starts before the lead, and only on >=4 cores.
 parallel:=p.screenPNG&&runtime.GOMAXPROCS(0)>=4
 if parallel{launch(1)}
 lead:=w.lanes[0].encodeBand(img,p,layout[0].y,layout[0].h)
 if !parallel{launch(1)}
 if err:=write(0,lead);err!=nil{return 0,err}
 total:=len(lead.data)+4
 // Only after the lead bytes have actually entered the local sink, fill
 // the other experimental lanes and reuse lane zero for its next strip.
 for i:=2;i<=m.lanes;i++{launch(i)}
 for index:=1;index<len(layout);index++{
  b:=<-ready[index%m.lanes]
  if err:=write(index,b);err!=nil{return 0,err}
  total+=len(b.data)+4
  launch(index+m.lanes)
 }
 return total,nil
}

type geometrySample163 struct{first,encode,decode,full,bytes,leadBytes int64}
func(w *geometryWriter163)measure(p video,sink *geometrySink163,dst []byte)(s geometrySample163,e error){
 sink.payload.Reset();sink.calls=0;sink.first=0
 p.bands.encode=0
 sink.start=time.Now()
 n,e:=w.emit(p,sink)
 s.first=sink.first.Microseconds();s.encode=time.Since(sink.start).Microseconds();s.bytes=int64(n)
 if e!=nil||n!=sink.payload.Len()||n<=0{return s,fmt.Errorf("encode bytes=%d sink=%d: %v",n,sink.payload.Len(),e)}
 // Force a full pixel reconstruction: no optimistic cache, skipped row
 // or previous surface may receive a passing measurement.
 payload:=sink.payload.Bytes()
 row:=0
 start:=time.Now()
 for len(payload)>0{
  if len(payload)<4{return s,fmt.Errorf("truncated header")}
  kind:=payload[0]
  size:=int(binary.BigEndian.Uint32(payload)&0xffffff)
  if row==0{s.leadBytes=int64(size+4)}
  payload=payload[4:]
  if size<4||size>len(payload){return s,fmt.Errorf("truncated payload")}
  h,err:=splitDecodeStrip(kind,payload[:size],dst,row,p.width,p.height)
  if err!=nil{return s,fmt.Errorf("row %d kind %d: %v",row,kind,err)}
  row+=h;payload=payload[size:]
 }
 s.decode=time.Since(start).Microseconds();s.full=time.Since(sink.start).Microseconds()
 if row!=p.height||!bytes.Equal(dst,p.bands.pixels){return s,fmt.Errorf("incomplete/nonexact frame: rows=%d",row)}
 return s,nil
}

// Scroll an actual editor fixture by 29 rows in its content to a fresh
// independent frame. Both frames deliberately differ; no delta or cache.
func geometryScrollPair163(frames [2]video)[2]video{
 for phase:=0;phase<2;phase++{
  p:=frames[phase]
  f:=*p.bands
  f.pixels=bytes.Clone(f.pixels)
  const w,height,top,bottom,d=1920,1080,64,1024,29
  src:=p.bands.pixels
  for y:=top;y<bottom;y++{
   sy:=top+(y-top+d*(phase+1))%(bottom-top)
   copy(f.pixels[y*w*4:(y+1)*w*4],src[sy*w*4:(sy+1)*w*4])
  }
  if len(f.pixels)!=w*height*4{panic("scroll fixture size")}
  p.bands=&f;frames[phase]=p
 }
 return frames
}
func geometryQuantiles163(values []int64)(median,p95,max int64){
 sort.Slice(values,func(i,j int)bool{return values[i]<values[j]})
 if len(values)==0{return 0,0,0}
 return values[len(values)/2],values[(len(values)*95+99)/100-1],values[len(values)-1]
}

// Paired same-runner A/B. The new geometry is rejected, not silently
// substituted for the current encoder, if any trial becomes nonexact or
// loses a tail row. Include all trials and maxima, not only fast samples.
func TestInkGeometry163(t *testing.T){
 modes:=[]geometryMode163{
  {name:"production",production:true},
  {name:"same-2lane",lanes:2,first:48,second:240,tail:144},
  {name:"split-2lane",lanes:2,first:48,second:96,tail:144},
  {name:"short-tail-2lane",lanes:2,first:48,second:96,tail:96},
  {name:"same-4lane",lanes:4,first:48,second:240,tail:144},
  {name:"split-4lane",lanes:4,first:48,second:96,tail:144},
  {name:"short-tail-4lane",lanes:4,first:48,second:96,tail:96},
 }
 orig:=split163Fixture()
 scenes:=[][2]video{orig[0],orig[1],geometryScrollPair163(orig[0])}
 names:=[]string{"editor-full","window-switch","scroll-full"}
 const trials=24
 t.Logf("geometry163 hostGOMAXPROCS=%d synthetic-only native1080p no capture/network/present trialsPerModeScene=%d",runtime.GOMAXPROCS(0),trials)
 for si,frames:=range scenes{
  writers:=make([]geometryWriter163,len(modes))
  sinks:=make([]geometrySink163,len(modes))
  dst:=make([]byte,len(frames[0].bands.pixels))
  for i,m:=range modes{writers[i].mode=m}
  warmFailed:=make([]int,len(modes))
  messages:=make([]string,len(modes))
  // Validate scheduler harness vs the actual production path byte for byte
  // on both phases (without relying on a passing pixel decode). Also warm
  // every mode's independent buffers before timing.
  for phase,p:=range frames{
   for k:=range modes{
    _,err:=writers[k].measure(p,&sinks[k],dst)
    if err!=nil{
     warmFailed[k]++
     if messages[k]==""{messages[k]=err.Error()}
     if k<2&&si<2{t.Fatal("baseline/harness must remain exact",names[si],phase,k,err)}
    }
   }
   if !bytes.Equal(sinks[0].payload.Bytes(),sinks[1].payload.Bytes()){t.Fatal("same-geometry harness changed production wire",names[si],phase)}
  }
  samples:=make([][]geometrySample163,len(modes))
  failed:=make([]int,len(modes))
  for i:=0;i<trials;i++{
   for j:=range modes{
    k:=(i+j)%len(modes)
    p:=frames[i%2]
    s,err:=writers[k].measure(p,&sinks[k],dst)
    if err!=nil{
     failed[k]++
     if messages[k]==""{messages[k]=err.Error()}
     continue
    }
    samples[k]=append(samples[k],s)
   }
  }
  for k,m:=range modes{
   if failed[k]>0||warmFailed[k]>0{
    t.Logf("geometry163 scene=%s mode=%s REJECT exactFailures=%d/%d warmFailures=%d successful=%d reason=%s",names[si],m.name,failed[k],trials,warmFailed[k],len(samples[k]),messages[k])
    if k<2&&si<2{t.Fatal("baseline/harness no longer exact")}
    continue
   }
   var first,encode,decode,full,sizes,leadSizes []int64
   var zeroFirst int
   var firstSum int64
   for _,s:=range samples[k]{
    first=append(first,s.first);encode=append(encode,s.encode);decode=append(decode,s.decode);full=append(full,s.full);sizes=append(sizes,s.bytes)
    leadSizes=append(leadSizes,s.leadBytes);firstSum+=s.first
    if s.first==0{zeroFirst++}
   }
   a,ap,am:=geometryQuantiles163(first);b,bp,bm:=geometryQuantiles163(encode);c,cp,cm:=geometryQuantiles163(decode);d,dp,dm:=geometryQuantiles163(full);e,ep,em:=geometryQuantiles163(sizes)
   l,lp,lm:=geometryQuantiles163(leadSizes)
   t.Logf("geometry163 scene=%s mode=%s exact=%d/%d firstUs=%d/%d/%d firstMeanUs=%d encodeUs=%d/%d/%d decodeUs=%d/%d/%d fullUs=%d/%d/%d bytes=%d/%d/%d leadBytes=%d/%d/%d zeroFirst=%d (median/P95/max; local codec wall time, no screen display)",names[si],m.name,len(samples[k]),trials,a,ap,am,firstSum/int64(len(samples[k])),b,bp,bm,c,cp,cm,d,dp,dm,e,ep,em,l,lp,lm,zeroFirst)
  }
 }
}
