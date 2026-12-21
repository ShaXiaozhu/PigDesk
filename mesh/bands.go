package mesh

import (
 "bytes"
 "compress/zlib"
 "encoding/binary"
 "image"
 "image/jpeg"
 "net"
 "time"
 "runtime"
)

// The raw surface stays owned by captureState until the synchronous writer
// finishes. Every band starts on a JPEG MCU boundary. One ACK per image.
type bandFrame struct{
 stale func()bool
 rollback func()
 aborted bool
 planar,vertical,fastMasks bool
 revisit,lead,ink,sparse bool; dirty uint16; pixels,prior []byte; encode time.Duration; reuse,force,narrow bool }
type relayWriter struct{
 store stripStore
 history bandHistory
 sparse sparseWriter
 ink inkWriter
 spare *relayWriter
 tail [2]*relayWriter
 flat,legacy,predict flatPNG
 lossless screenPNG
 jpeg,packed bytes.Buffer
 compressor *zlib.Writer
}

func(r *relayWriter)pack(kind byte,data []byte)(byte,[]byte){
 if len(data)<3072||len(data)>2097152{return kind,data}
 r.packed.Reset()
 var header [4]byte
 binary.BigEndian.PutUint32(header[:],uint32(len(data)))
 header[0]=kind
 r.packed.Write(header[:])
 if r.compressor==nil{
  r.compressor,_=zlib.NewWriterLevel(&r.packed,zlib.BestSpeed)
 }else{r.compressor.Reset(&r.packed)}
 if _,err:=r.compressor.Write(data);err!=nil{return kind,data}
 if err:=r.compressor.Close();err!=nil||r.packed.Len()*100>len(data)*94{return kind,data}
 return 13,r.packed.Bytes()
}

func(r *relayWriter)bands(c net.Conn,wire *videoWriter,p video)(int,error){
 return r.bandsWithLanes(c,wire,p,runtime.GOMAXPROCS(0),4)
}

func(r *relayWriter)bandsWithLanes(c net.Conn,wire *videoWriter,p video,procs,maxLanes int)(int,error){
 // Bound decoder work on tall displays. Avoid a one-row final image.
 rows:=max(96,((p.height+127)/128)*16)
 // A smaller first packet can leave while the second lane encodes
 // the remainder of the first two strips. Keep later boundaries intact.
 first:=rows
 // The rebalanced second strip can overlap both original damage bits.
 // Retain canonical boundaries whenever either carries a patch.
 if p.bands.lead&&rows>96&&rows<=240&&(!p.bands.reuse||p.bands.force||p.bands.dirty&3==0){
  first=96
  if p.bands.vertical&&rows<=192{first=80}
  if p.bands.fastMasks&&rows>=128&&rows<=192{first=48}
 }
 stale:=func(end int)bool{
  return end<p.height&&p.bands.stale!=nil&&p.bands.rollback!=nil&&
   (p.bands.force||end*2<=p.height)&&p.bands.stale()
 }
 discard:=func(settle func())error{
  // Send the marker in order immediately. Encoder lanes do not touch
  // the writer, so their teardown can overlap this write.
  if err:=wire.send(c,19,[]byte{1});err!=nil{return err}
  if settle!=nil{settle()}
  p.bands.rollback()
  p.bands.aborted=true
  return nil
 }
 // Catch input that arrived while this frame was still being captured.
 // All encoders merge a final fragment shorter than 16 rows, so such a
 // one-band frame remains ineligible for a discard.
 if first+16<=p.height&&stale(first){return 0,discard(nil)}

 img:=&image.RGBA{Pix:p.bands.pixels,Stride:p.width*4,Rect:image.Rect(0,0,p.width,p.height)}
 // Keep the first strip contending with at most one other encoder. Once
 // its bytes are written, add tail workers for independent ink frames.
 // Leave cached/revisit frames on the same two lanes to retain cache ownership.
 if r.spare==nil{r.spare=&relayWriter{}}
 count:=2
 if maxLanes==4&&procs>=4&&p.screenPNG&&p.bands.ink&&(p.bands.force||!p.bands.reuse&&!p.bands.revisit)&&3*rows+16<=p.height{
  count=4
  for i:=range r.tail{
   if r.tail[i]==nil{r.tail[i]=&relayWriter{}}
  }
 }
 lanes:=[4]*relayWriter{r,r.spare,r.tail[0],r.tail[1]}
 var ready [4]chan encodedBand
 var active [4]bool
 var pendingHistory [4]encodedBand
 for i:=range count{ready[i]=make(chan encodedBand,1)}
 take:=func(i int)encodedBand{
  band:=<-ready[i]
  active[i]=false
  return band
 }
 join:=func(){
  for i,busy:=range active{
   if busy{take(i)}
  }
 }
 remember:=func(i int,b encodedBand){
  if b.historyPixels!=nil{
   lanes[i].history.remember(b.historyPixels,b.historyY,p.width,p.quality,b)
  }
 }
 flushHistory:=func(){
  for i,b:=range pendingHistory{
   remember(i,b)
   pendingHistory[i]=encodedBand{}
  }
 }
 // All encoder jobs have joined on every return. The final records can
 // wait until their actual writes, and the capture remains pinned here.
 settle:=func(){join();flushHistory()}
 defer settle()
 launch:=func(i,y int){
  height:=rows
  if y==first{height=2*rows-first}
  previous:=pendingHistory[i]
  pendingHistory[i]=encodedBand{}
  active[i]=true
  go func(){
   // Preserve the lane's original unwrapped output before encoding into
   // its buffers again. This copy can overlap the other lane's write.
   remember(i,previous)
   ready[i]<-lanes[i].encodeBand(img,p,y,height)
  }()
 }
 parallel:=p.screenPNG&&procs>=4&&first+16<=p.height
 if parallel{launch(1,first)}
 band:=r.encodeBand(img,p,0,first)
 if !parallel&&band.end<p.height{launch(1,band.end)}
 total:=0
 var encodedUntil time.Time
 nextY:=2*rows
 for i:=0;;i=(i+1)%count{
  // Report wall time spent encoding, without double counting overlap.
  from:=band.started
  if encodedUntil.After(from){from=encodedUntil}
  if band.finished.After(from){
   p.bands.encode+=band.finished.Sub(from)
   encodedUntil=band.finished
  }
  more:=band.end<p.height
  err:=band.err
  // Stop only at a packet boundary and join the other encoder before
  // restoring the capture reference. The discarded frame earns no credit.
  if err==nil&&stale(band.end){return total,discard(settle)}
  kind,data:=band.kind,band.data
  if err==nil&&p.bands.revisit&&!p.bands.force{kind,data=r.store.wrap(kind,data)}
  if err==nil{err=r.sendBand(c,wire,kind,data)}
  if err!=nil{return total,err}
  total+=len(data)+4
  // Only sent encodings enter the history. Keep both slices pinned
  // until this lane starts its next job or flushHistory runs.
  if band.historyPixels!=nil{pendingHistory[i]=band}
  if !more{return total,nil}
  if i==0&&band.end==first{
   for lane:=2;lane<count&&nextY+16<=p.height;lane++{
    launch(lane,nextY)
    nextY+=rows
   }
  }
  if nextY+16<=p.height{
   launch(i,nextY)
   nextY+=rows
  }
  band=take((i+1)%count)
 }
}

type encodedBand struct{
 end int
 kind byte
 data []byte
 started,finished time.Time
 err error
 historyPixels []byte
 historyY int
}

func(r *relayWriter)standardBand(img *image.RGBA,p video,y,rows int)encodedBand{
  end:=min(p.height,y+rows)
  if p.height-end<16{end=p.height}
  start:=time.Now()
  r.jpeg.Reset()
  r.jpeg.Write([]byte{byte(y>>8),byte(y)})
  strip:=img.SubImage(image.Rect(0,y,p.width,end)).(*image.RGBA)
  // The previous capture stays pinned until all workers have joined.
  // Compare every raw byte, including edge rows, before referencing it.
  if p.bands.reuse&&!p.bands.force&&p.bands.dirty&(1<<uint(y/rows))==0&&len(p.bands.prior)==len(img.Pix){
   h:=end-y
   now,prior:=img.Pix[y*img.Stride:end*img.Stride],p.bands.prior[y*img.Stride:end*img.Stride]
   if bytes.Equal(now,prior){
    return encodedBand{end:end,kind:15,data:[]byte{byte(y>>8),byte(y),byte(h>>8),byte(h)},started:start,finished:time.Now()}
   }
   // Narrow changes in otherwise static strips do not justify sending
   // the whole width. Only exact RGB is allowed for these replacements.
   if p.bands.narrow{
    d:=damage(now,prior,p.width,h)
    if !d.Empty()&&d.Dx()*4<=p.width{
     x:=min(d.Min.X,p.width-2)
     tile:=img.SubImage(image.Rect(x,y,d.Max.X,end)).(*image.RGBA)
     data:=r.flat.encode(tile,[]byte{byte(y>>8),byte(y),byte(x>>8),byte(x)})
     if data!=nil&&len(data)<=8192{
      return encodedBand{end:end,kind:17,data:data,started:start,finished:time.Now()}
     }
    }
   }
  }
  // Reuse the same UI classification throughout this pinned strip.
  // No samples are used to change pixels or infer reference equality.
  uiLike:=p.screenPNG&&flatScreen(strip)
  // Text over gradients often compresses better after horizontal
  // prediction. Short-circuit only for compact, exact RGB results.
  // Avoid speculative JPEG, palette and RGB workers in this case.
  var predicted []byte
  if uiLike&&smoothSteps(strip){
   r.predict.sub=true
   predicted=r.predict.encode(strip,[]byte{byte(y>>8),byte(y)})
   if predicted!=nil&&len(predicted)*8<=p.width*(end-y){
    return encodedBand{end:end,kind:12,data:predicted,started:start,finished:time.Now()}
   }
  }
  // On multi-colour text a compact exact result can finish before
  // a full JPEG plus a second PNG. Keep the palette path for icons.
  var tried []byte
  var indexed *image.Paletted
  paletteReady:=false
  if uiLike&&predicted==nil{
   indexed=r.lossless.exactPalette(strip)
   paletteReady=true
   if indexed==nil{
    tried=r.flat.encode(strip,[]byte{byte(y>>8),byte(y)})
    if tried!=nil&&len(tried)*10<=p.width*(end-y){
     return encodedBand{end:end,kind:12,data:tried,started:start,finished:time.Now()}
    }
   }
  }
  // Race read-only encoders, never two frames. Each candidate must
  // finish before the capture buffer can be reused, including on error.
  var candidate,flat chan []byte
  if uiLike&&runtime.GOMAXPROCS(0)>1{
   if tried==nil&&y!=0&&runtime.GOMAXPROCS(0)>=4{
    flat=make(chan []byte,1)
    go func(){flat<-r.flat.encode(strip,[]byte{byte(y>>8),byte(y)})}()
   }
   candidate=make(chan []byte,1)
   go func(y int){
    candidate<-r.lossless.smallerPrepared(strip,[]byte{byte(y>>8),byte(y)},2097152,uiLike,paletteReady,indexed)
   }(y)
  }
  err:=jpeg.Encode(&r.jpeg,strip,&jpeg.Options{Quality:p.quality})
  if err!=nil{
   if candidate!=nil{<-candidate}
   if flat!=nil{<-flat}
   return encodedBand{end:end,err:err}
  }
  kind,data:=r.pack(12,r.jpeg.Bytes())
  var better []byte
  if candidate!=nil{
   better=<-candidate
   // In parallel mode only the JPEG worker knows the final packed size.
   // Retry the original RGB path if palette overhead would displace a
   // previously lossless band.
   if r.lossless.indexed&&len(better)*100>len(data)*94{
    better=r.lossless.originalPNG(strip,r.jpeg.Bytes()[:2],len(data))
   }
  }else if p.screenPNG&&runtime.GOMAXPROCS(0)==1{
   better=r.lossless.smallerPrepared(strip,r.jpeg.Bytes()[:2],len(data),uiLike,paletteReady,indexed)
  }
  if better!=nil&&len(better)*100<=len(data)*94{
   kind,data=12,better
  }
  var raw []byte
  if tried!=nil{raw=tried}else if flat!=nil{raw=<-flat}else if y!=0&&uiLike&&!r.lossless.indexed{
   raw=r.flat.encode(strip,r.jpeg.Bytes()[:2])
  }
  if raw!=nil&&len(raw)*100<=len(data)*94{
   kind,data=12,raw
  }else if raw!=nil&&!r.lossless.indexed&&(kind!=12||data[2]!=0x89){
   // Deflate levels are not monotonic. Never displace a lossless
   // v147 result with JPEG just because a denser search missed it.
   if r.legacy.z==nil{r.legacy.z,_=zlib.NewWriterLevel(&r.legacy.out,3)}
   prev:=r.legacy.encode(strip,r.jpeg.Bytes()[:2])
   if prev!=nil&&len(prev)*100<=len(data)*94{kind,data=12,prev}
  }
  if predicted!=nil&&len(predicted)<len(data){kind,data=12,predicted}
  return encodedBand{end:end,kind:kind,data:data,started:start,finished:time.Now()}
}

// Use the one ordered sender for both the optional frame-local records
// and the band itself. Encoder workers never touch its packet buffers.
func(r *relayWriter)sendBand(c net.Conn,wire *videoWriter,kind byte,data []byte)error{
 return wire.sendFrame(c,kind,data,true)
}

// A patch may have used JPEG or copied a scroll tile. Refresh every
// intersected band before allowing that part of the image to be reused.
// Mirror the sender's short final strip merge. The layout has <=8 bands.
func touchedBands(height,top,bottom int)uint16{
 if top<0||bottom<=top||bottom>height{return 0xffff}
 rows:=max(96,((height+127)/128)*16)
 var mask uint16
 for y:=0;y<height;y+=rows{
  end:=min(height,y+rows)
  if height-end<16{end=height}
  if y<bottom&&end>top{mask|=1<<uint(y/rows)}
  if end==height{break}
 }
 return mask
}
