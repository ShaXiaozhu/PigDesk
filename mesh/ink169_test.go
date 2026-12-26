package mesh

import (
 "bytes"
 "slices"
 "testing"
 "time"
)

func TestRelayPaperColumns169(t *testing.T){
 // Alternate geometry, background and foreground density. Reuse encoder
 // buffers to detect stale mask or predictor state between strips.
 var ref,fast inkWriter
 ref.scalarColumns=true
 for round:=0;round<3;round++{
  for _,shape:=range [][2]int{{1920,240},{1920,72},{512,144},{517,141},{256,16}}{
   w,h:=shape[0],shape[1]
   src:=bytes.Repeat([]byte{byte(round),240,219,255},w*h)
   if round!=1{
    for y:=0;y<h;y++{
     for x:=0;x<w;x++{
      if x>=w/4&&(x+y)%13!=1{continue}
      i:=(y*w+x)*4
      color:=byte(x+y)
      if x<w/8{color=byte(x/16)}
      copy(src[i:i+3],[]byte{color,byte(y*7),byte(255-color)})
     }
    }
   }
   for _,compact:=range []bool{false,true}{
    for _,wr:=range []*inkWriter{&ref,&fast}{
     wr.vertical,wr.planar,wr.fastMasks=true,true,compact
    }
    old:=ref.encode(src,w,h,48)
    pkt:=fast.encode(src,w,h,48)
    if len(pkt)==0||!bytes.Equal(old,pkt){t.Fatal("wire",round,shape,compact)}
    dst:=make([]byte,len(src))
    if !DecodeInk(pkt,dst)||!bytes.Equal(dst,src){t.Fatal("pixels",round,shape,compact)}
   }
   src[len(src)-1]=0
   if fast.encode(src,w,h,48)!=nil{t.Fatal("alpha",shape)}
  }
 }
}

func TestRelayFullEncode169(t *testing.T){
 p:=editorVideo()
 f:=p.bands
 f.ink,f.lead,f.force,f.planar,f.vertical,f.fastMasks=true,true,true,true,true,true
 var writer [2]relayWriter
 writer[0].ink.scalarColumns=true
 writer[0].spare=&relayWriter{ink:inkWriter{scalarColumns:true}}
 for i:=range writer[0].tail{writer[0].tail[i]=&relayWriter{ink:inkWriter{scalarColumns:true}}}
 var sinks [2]wireSink
 var wires [2]videoWriter
 emit:=func(mode int){
  s:=&sinks[mode]
  s.payload.Reset()
  f.encode=0
  size,err:=writer[mode].bandsWithLanes(s,&wires[mode],p,4,4)
  if err!=nil||size!=s.payload.Len(){t.Fatal("encode",err,size)}
 }
 emit(0)
 emit(1)
 original:=bytes.Clone(sinks[0].payload.Bytes())
 dst:=make([]byte,len(f.pixels))
 if !bytes.Equal(original,sinks[1].payload.Bytes())||
    !decodeFullCodec163(original,dst,DecodeInk)||!bytes.Equal(dst,f.pixels){
  t.Fatal("full wire or pixel mismatch")
 }
 // The two encoders use the same four production lanes and in-memory
 // sink. Alternate order in long batches even on coarse Windows clocks.
 const reps=12
 var elapsed [2][]int64
 for pass:=0;pass<9;pass++{
  for step:=0;step<2;step++{
   mode:=(pass+step)%2
   start:=time.Now()
   for i:=0;i<reps;i++{emit(mode)}
   elapsed[mode]=append(elapsed[mode],time.Since(start).Microseconds()/reps)
   if !bytes.Equal(original,sinks[mode].payload.Bytes()){t.Fatal("reused wire",mode)}
  }
 }
 slices.Sort(elapsed[0])
 slices.Sort(elapsed[1])
 t.Logf("encode169 1080p editor full four-lane medianUs v168=%d paper=%d bytes=%d wireEqual=true pixelExact=true",elapsed[0][4],elapsed[1][4],len(original))
}
