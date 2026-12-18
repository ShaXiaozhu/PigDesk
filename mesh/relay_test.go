package mesh

import (
 "bytes"
 "encoding/binary"
 "image"
 "image/color"
 "image/jpeg"
 "slices"
 "testing"
 "time"
)

func TestRelayDelayGuard(t *testing.T){
 start:=time.Unix(1000,0)
 var g linkGuard
 g.configure(true,true,start)
 if g.level!=2{t.Fatal("relay start")}
 for _,ms:=range []int{4861,3577,5829}{
  ack:=start.Add(time.Duration(ms)*time.Millisecond)
  g.observe(start,ack,185000)
  start=ack.Add(2*time.Second)
  g.configure(true,true,start)
  if g.level!=4{t.Fatal("lost slow path",ms)}
 }
 for i:=0;i<6;i++{
  g.observe(start,start.Add(100*time.Millisecond),250)
  start=start.Add(200*time.Millisecond)
 }
 if g.level!=4{t.Fatal("cursor promoted stream")}
 for i:=0;i<24;i++{
  g.observe(start,start.Add(160*time.Millisecond),10000)
  start=start.Add(time.Second)
 }
 if g.level!=0{t.Fatal("no recovery",g)}
 g.configure(true,true,start)
 if g.level!=0{t.Fatal("repeated options reset healthy path")}
 g.observe(start,start.Add(4*time.Second),200000)
 var w frameWindow
 w.push(0,90000,true,start)
 if !g.drain(&w){t.Fatal("large pending frame")}
 w.pop(start.Add(4*time.Second))
 if g.drain(&w){t.Fatal("empty queue blocked")}
 g.configure(false,true,start)
 if g.level!=0||g.enabled{t.Fatal("opt out")}
}
func TestRelayBounds(t *testing.T){
 g:=linkGuard{level:4,enabled:true}
 for _,o:=range []options{
  {fast:true,patch:true,adaptive:true},{fast:true,patch:true},
  {fast:true,adaptive:true},{fast:true,avc:true,adaptive:true},
 }{
  p,b:=o.resolve([]display{{0,0,1920,1080}},profiles[2])
  orig:=p
  g.apply(&p,b)
  if o.patch&&o.adaptive{
   if p.width!=640||p.height!=360||p.quality!=34||p.display!=orig.display{t.Fatal(p)}
  }else if p!=orig{t.Fatal("unrequested resize")}
  if int(binary.BigEndian.Uint16(b[2:]))!=p.width||int(binary.BigEndian.Uint16(b[4:]))!=p.height{t.Fatal("wrong layout")}
 }
}

// Synthetic text-like pattern only. Measure actual JPEG bytes and model
// a FIFO link; neither the measured app bitrate nor session probe is a
// measurement of link capacity or propagation alone.
func TestDocumentLink(t *testing.T){
 sizes:=map[int]int{}
 for level:=0;level<=4;level++{
  p,b:=(options{fast:true,patch:true,adaptive:true}).resolve([]display{{0,0,1920,1080}},profiles[2])
  g:=linkGuard{level:level,enabled:true}
  g.apply(&p,b)
  img:=image.NewRGBA(image.Rect(0,0,p.width,p.height))
  for y:=0;y<p.height;y++{
   for x:=0;x<p.width;x++{
    u,v:=x*1920/p.width,y*1080/p.height
    c:=uint8(235)
    if u>360&&u<1560{c=255}
    if u>530&&u<1390&&v>160&&v<980&&v%37<18&&u%20<15&&((u%15)*7+(v%18)*3+u/20)%11<4{c=55}
    img.SetRGBA(x,y,color.RGBA{c,c,c,255})
   }
  }
  var buf bytes.Buffer
  if err:=jpeg.Encode(&buf,img,&jpeg.Options{Quality:p.quality});err!=nil{t.Fatal(err)}
  sizes[level]=buf.Len()
  t.Logf("level %d width %d bytes %d",level,p.width,buf.Len())
 }
 for _,rate:=range []int{230,340,390}{
  run:=func(adapt bool)time.Duration{
   var guard linkGuard
   var w frameWindow
   start:=time.Unix(1000,0)
   guard.configure(adapt,true,start)
   next,free:=start,start
   var acks []time.Time
   var times []time.Duration
   input:=start
   for len(times)<600{
    for w.blocked()||guard.drain(&w){
     ack:=acks[0];acks=acks[1:]
     if next.Before(ack){next=ack}
     slot:=w.slots[w.head]
     guard.observe(slot.sent,ack,slot.size)
     w.pop(ack)
    }
    if free.Before(next){free=next}
    size:=sizes[guard.level]
    free=free.Add(time.Duration(size*8)*time.Millisecond/time.Duration(rate))
    for len(times)<600&&!input.Add(200*time.Millisecond).After(next){
     times=append(times,free.Add(200*time.Millisecond).Sub(input))
     input=input.Add(50*time.Millisecond)
    }
    w.push(0,size,true,next)
    acks=append(acks,free.Add(400*time.Millisecond))
    next=next.Add(time.Second/30)
   }
   slices.Sort(times)
   return times[569]
  }
  fixed,adaptive:=run(false),run(true)
  t.Logf("%d kbps, fixed 1080p vs guarded JPEG input P95 %v -> %v",rate,fixed,adaptive)
  if adaptive>=fixed{t.Fatal("no gain")}
 }
}

func TestSmallUpdatesShareGuardBudget(t *testing.T){
 g:=linkGuard{enabled:true,level:4}
 w:=frameWindow{}
 w.pace.expand=true
 for i:=0;i<4;i++{
  if g.drain(&w)||w.blocked(){t.Fatal("premature small update stall",i)}
  w.push(9,1200,true,time.Unix(0,0))
 }
 if !w.blocked(){t.Fatal("patch credit cap")}
 w=frameWindow{}
 w.pace.expand=true
 w.push(9,8192,true,time.Unix(0,0))
 w.push(8,8192,true,time.Unix(0,0))
 if !g.drain(&w){t.Fatal("missing byte cap")}
}
