package mesh

import (
 "image"
 "slices"
 "testing"
 "time"
)

func TestDamageBounds(t *testing.T){
 const w,h=1919,1079
 a:=make([]byte,w*h*4)
 b:=make([]byte,len(a))
 if !damage(a,b,w,h).Empty(){t.Fatal("idle desktop")}
 set:=func(x,y int){a[(y*w+x)*4+2]=255}
 set(233,357)
 if got:=damage(a,b,w,h);got!=image.Rect(224,352,240,368){t.Fatal(got)}
 set(1918,1078)
 if got:=damage(a,b,w,h);got!=image.Rect(224,352,w,h){t.Fatal(got)}
 set(0,0)
 if got:=damage(a,b,w,h);got!=image.Rect(0,0,w,h){t.Fatal(got)}
}
func TestPressureRecovery(t *testing.T){
 var q pressure
 const period=16*time.Millisecond
 q.observe(time.Second,period)
 if q.quality(68)!=68{t.Fatal("one jitter spike")}
 for i:=0;i<18;i++{q.observe(time.Second,period)}
 if q.quality(46)!=32||q.quality(68)>=68{t.Fatal(q)}
 for i:=0;i<96;i++{q.observe(0,period)}
 if q.quality(68)!=68{t.Fatal("no recovery")}
}

func TestOrderedPatchCredits(t *testing.T){
 var w frameWindow
 for round:=0;round<100;round++{
  w.pace.expand=true
  for i:=0;i<4;i++{
   if w.blocked(){t.Fatal("early stall",round,i)}
   w.push(8,8192,true,time.Time{})
  }
  if !w.blocked(){t.Fatal("unbounded patches")}
  if w.pop(time.Time{})||w.blocked(){t.Fatal("patch credit")}
  w.push(0,50000,true,time.Time{})
  for i:=0;i<3;i++{
   if !w.blocked()||w.pop(time.Time{}){t.Fatal("full frame must drain in order")}
  }
  if w.blocked()||!w.pop(time.Time{}){t.Fatal("lost pressure sample")}
  for _,kind:=range []byte{0,4,7,8}{
   w.push(kind,8193,false,time.Time{})
   w.push(8,400,true,time.Time{})
   if !w.blocked(){t.Fatal("extended ineligible window",kind)}
   w.pop(time.Time{});w.pop(time.Time{})
  }
 }
}

func TestPatchPace(t *testing.T){
 for _,gap:=range []int{17,128}{
  var p patchPace
  start:=time.Unix(1000,0)
  ms:=time.Millisecond
  p.observe(true,start,start.Add(200*ms))
  if p.expand{t.Fatal("cold start")}
  p.observe(true,start.Add(17*ms),start.Add(time.Duration(200+gap)*ms))
  if p.expand!=(gap==17){t.Fatal("incorrect pacing",gap)}
  p.observe(true,start.Add(34*ms),start.Add(460*ms))
  if p.expand||p.cooldown==0{t.Fatal("missed queue growth")}
  p.observe(true,start.Add(51*ms),start.Add(477*ms))
  if p.expand{t.Fatal("premature recovery")}
 }
}

// Deterministic FIFO link, 4 KiB regions, 200 ms propagation round trip.
// Exercises the real credit controller; excludes codec and OS scheduling.
func TestPatchLinkBudget(t *testing.T){
 simulate:=func(kbps int,legacy bool)(int,time.Duration){
  var w frameWindow
  var acks []time.Time
  start:=time.Unix(1000,0)
  next,free:=start,start
  var worst time.Duration
  count:=0
  for {
   for w.blocked(){
    if next.Before(acks[0]){next=acks[0]}
    w.pop(acks[0])
    if legacy{w.pace.expand=false}
    acks=acks[1:]
   }
   if next.Sub(start)>=10*time.Second{return count,worst}
   if free.Before(next){free=next}
   free=free.Add(4096*8*time.Millisecond/time.Duration(kbps))
   worst=max(worst,free.Sub(next))
   w.push(8,4096,true,next)
   acks=append(acks,free.Add(200*time.Millisecond))
   next=next.Add(time.Second/60)
   count++
  }
 }
 for _,kbps:=range []int{256,10000}{
  old,prior:=simulate(kbps,true)
  now,delay:=simulate(kbps,false)
  t.Logf("%d kbps: %d -> %d updates, peak queue + transmission %v -> %v",kbps,old,now,prior,delay)
  if delay>prior || now<old || kbps==10000 && now<180{t.Fatal("link regression")}
 }
}

func TestMotionFIFO(t *testing.T){
 // Same sender rate, size and link. Only the credit policy changes.
 run:=func(kind byte,kbps int,adaptive bool)(int,time.Duration,time.Duration){
  var w frameWindow
  var acks []time.Time
  start:=time.Unix(12345,0)
  next,free:=start,start
  // Probe every 10 ms for nine seconds, allowing a one-second tail.
  // Input takes 100 ms to reach the host. Use the next capture after
  // arrival and add the return propagation after serialization.
  input:=start
  var response []time.Duration
  worst:=time.Duration(0)
  count:=0
  for {
   for w.blocked(){
    if next.Before(acks[0]){next=acks[0]}
    w.pop(acks[0]);acks=acks[1:]
   }
   if next.Sub(start)>=10*time.Second{
    if len(response)!=900{t.Fatal("missing probes",len(response))}
    slices.Sort(response)
    return count,worst,response[854]
   }
   if free.Before(next){free=next}
   free=free.Add(32768*8*time.Millisecond/time.Duration(kbps))
   worst=max(worst,free.Sub(next))
   for input.Sub(start)<9*time.Second&&!input.Add(100*time.Millisecond).After(next){
    response=append(response,free.Add(100*time.Millisecond).Sub(input))
    input=input.Add(10*time.Millisecond)
   }
   w.push(kind,32768,adaptive,next)
   acks=append(acks,free.Add(200*time.Millisecond))
   next=next.Add(time.Second/30);count++
  }
 }
 for _,kind:=range []byte{0,4,8}{
  for _,rate:=range []int{2000,20000}{
   old,prior,old95:=run(kind,rate,false)
   now,peak,new95:=run(kind,rate,true)
   t.Logf("kind %d %d kbps: %d -> %d, peak queue + transmission %v -> %v",kind,rate,old,now,prior,peak)
   t.Logf("Input to next received frame P95: %v -> %v",old95,new95)
   if new95>old95||rate==20000&&new95>=old95{t.Fatal("input latency regression")}
   if peak>prior||now<old||rate==20000&&now<240{t.Fatal("motion regression")}
  }
 }
}
func TestMotionBackoff(t *testing.T){
 var p motionPace
 base:=time.Unix(1234,0)
 for i:=0;i<9;i++{
  sent:=base.Add(time.Duration(i)*30*time.Millisecond)
  p.observe(sent,sent.Add(180*time.Millisecond))
 }
 if p.limit!=6{t.Fatal("no expansion")}
 sent:=base.Add(270*time.Millisecond)
 if !p.observe(sent,sent.Add(300*time.Millisecond))||p.limit!=2{t.Fatal("no backoff")}
 var w frameWindow
 w.motion.limit=6
 for i:=0;i<3;i++{w.push(4,128*1024,true,base)}
 if !w.blocked(){t.Fatal("byte cap")}
}
