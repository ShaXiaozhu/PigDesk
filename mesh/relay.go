package mesh

import (
 "time"
)

// A separate absolute delay guard survives idle frames and long send gaps.
// Only use elapsed time measured on the host. A late consumer of a queued
// ACK must not turn a timely ACK into a slow-link sample.
type linkGuard struct{
 level,healthy int
 steady relayRecovery
 changed time.Time
 enabled,relay bool
}

// An isolated multi-second stall used to lock a 500–800 ms relay in
// its strictest mode even after substantial frames resumed a stable pace.
type relayRecovery struct {
 count int
 minRTT, lastRTT time.Duration
 lastACK time.Time
}

func (r *relayRecovery) sample(ack time.Time, elapsed time.Duration) bool {
 if r.count==0 || ack.Sub(r.lastACK)>3*time.Second || !ack.After(r.lastACK) ||
    elapsed>r.minRTT+60*time.Millisecond || elapsed>r.lastRTT+30*time.Millisecond {
  *r=relayRecovery{minRTT:elapsed}
 }
 r.minRTT=min(r.minRTT,elapsed)
 r.lastRTT,r.lastACK=elapsed,ack
 r.count++
 return r.count>=5
}

func(g *linkGuard) configure(enabled,relay bool,now time.Time){
 if !enabled{*g=linkGuard{};return}
 if relay&&!g.relay&&g.level==0{
  g.level=2;g.changed=now;g.healthy=0
 }
 if relay!=g.relay{g.steady=relayRecovery{}}
 g.enabled=true;g.relay=relay
}
func(g *linkGuard) observe(sent,ack time.Time,size int){
 if !g.enabled||ack.Before(sent)||ack.Before(g.changed){return}
 elapsed:=ack.Sub(sent)
 // Recover one step at a time, never beyond the initial relay budget.
 // Exclude ACKs for data already queued before the stall or last change.
 if g.relay && g.level>2 && elapsed>450*time.Millisecond && elapsed<=800*time.Millisecond &&
    !sent.Before(g.changed) && size>=16384 {
  g.healthy=0
  if g.steady.sample(ack,elapsed) && ack.Sub(g.changed)>=3*time.Second {
   g.level--
   g.changed=ack
   g.steady=relayRecovery{}
  }
  return
 }
 g.steady=relayRecovery{}
 // The ACK includes network, serialization and decode time. One multi-
 // second stall is sufficient even when frames are several seconds apart.
 if elapsed>=900*time.Millisecond{
  target:=2
  if elapsed>=1500*time.Millisecond{target=3}
  if elapsed>=3000*time.Millisecond{target=4}
  g.level=max(g.level,target);g.healthy=0;g.changed=ack
  return
 }
 if g.level==0{return}
 if elapsed>450*time.Millisecond{g.healthy=0;return}
 // Tiny cursor patches and heartbeats alone do not prove that a full
 // screen will fit. Permit a slow, one-step probe after sustained quiet.
 if size>=6000||ack.Sub(g.changed)>12*time.Second{g.healthy++}
 if g.healthy>=5&&ack.Sub(g.changed)>=3*time.Second{
  g.level--;g.healthy=0;g.changed=ack
 }
}

func(g linkGuard) drain(w *frameWindow)bool{
 if !g.enabled||w.count==0{return false}
 // A previously healthy relay can stall abruptly on a carrier handoff.
 // Require progress before sending a second large desktop image.
 if g.level==0{return g.relay&&w.slots[w.head].size>=128*1024}
 // Drain a large outstanding image before taking a new capture. Small
 // deltas may still overlap so a high propagation delay needn't stop them.
 budget:=[5]int{0,98304,49152,24576,16384}[g.level]
 pending:=0
 tiny:=true
 for i:=0;i<w.count;i++{
  s:=w.slots[(w.head+i)%len(w.slots)]
  pending+=s.size
  tiny=tiny&&s.small
 }
 return pending>=budget||(!tiny&&w.count>=2)
}

// One speculative update behind a large frame, or a bounded extension for
// small packets on stable paths. Only paced patches may use extra slots.
func(g linkGuard) preview(w *frameWindow)bool{
 if !g.enabled||w.count==0||w.count>=len(w.slots){return false}
 if w.count>=6{
  if !g.relay||g.level>2||w.congested||!w.pace.expand||w.pace.cooldown!=0{return false}
  // Require actual overlapping ACKs. Bound queued bytes independently
  // of RTT and allow only previews capped at 4 KiB by captureState.
  rtt:=w.pace.ack.Sub(w.pace.sent)
  if rtt<100*time.Millisecond||rtt>850*time.Millisecond||w.count>=min(16,2+int(rtt/(25*time.Millisecond))){return false}
  return w.allTiny()
 }
 if g.level==0{return w.count==1&&g.drain(w)||g.relay&&w.count>=4&&w.pace.expand&&w.pace.cooldown==0&&w.allTiny()}
 if w.count==1{return !w.slots[w.head].small}
 if w.pace.cooldown!=0||g.drain(w){return false}
 pending:=0
 for i:=0;i<w.count;i++{
  slot:=w.slots[(w.head+i)%len(w.slots)]
  if !slot.small{return false}
  pending+=slot.size
 }
 // Cold burst: allow at most four patches with <=4 KiB already
 // outstanding. A preview is itself limited to 4 KiB before commit.
 return w.pace.expand||w.count<4&&pending<=4096
}

// Two remaining ACK slots are reserved for actual user input. Only tiny
// outstanding deltas qualify. captureState still enforces the 4 KiB limit
// and rolls back the raw reference when the next update is too large.
func(g linkGuard)interactive(w *frameWindow)bool{
 if !g.enabled||!g.relay||w.count==0||w.count>=6||w.pace.cooldown!=0{return false}
 pending:=0
 for i:=0;i<w.count;i++{
  slot:=w.slots[(w.head+i)%len(w.slots)]
  if !slot.small{return false}
  pending+=slot.size
 }
 return pending<=8192
}

// Both notifications travel on the same ordered socket and FIFO. A partial
// report belongs to the oldest unacknowledged frame, never retires it, and
// permits at most one capture. Only a final ACK can free a slot.
type deliveryNotice struct{
 at time.Time
 span byte // 4 ms ticks from first header through decoding, zero for legacy
 units byte // 0 = final ACK, otherwise whole 2 KiB units decoded
}
func(g linkGuard) advance(w *frameWindow,n deliveryNotice)bool{
 if !g.enabled||!g.relay||g.level>3||w.count!=1||w.congested{return false}
 s:=&w.slots[w.head]
 if g.level==0&&s.size<128*1024{return false}
 if !s.banded||s.advanced||s.size<16384||s.size>384*1024{return false}
 received:=int(n.units)*2048
 elapsed:=n.at.Sub(s.sent)
 if elapsed<=0||received>=s.size||s.size-received>160*1024{return false}
 if s.size<49152{
  // Compact full frames still spend a complete RTT waiting on their
  // final ACK. On a slow propagation path, allow one successor only
  // after a timed report confirms most bytes delivered and a short tail.
  // Disable on a fast link, a growing queue or a decoder/link stall.
  remaining:=s.size-received
  span:=int(n.span)*4
  if g.level<2||n.span==0||span>120||elapsed>2400*time.Millisecond||
      received*5<s.size*3||remaining>16384||remaining*span>received*64||w.motion.cool>0{return false}
  s.advanced=true
  return true
 }
 if n.span==0{
  if g.level>2||elapsed>650*time.Millisecond||received*5<s.size*2{return false}
 }else{
  // Separate propagation from delivery. Even on a long path only
  // overlap a bounded tail, and never override a growing queue.
  span:=int(n.span)*4
  remaining:=s.size-received
  if elapsed>2400*time.Millisecond||span>240||received*3<s.size||
     remaining*span>received*160||w.motion.cool>0{return false}
  if elapsed>650*time.Millisecond||g.level==3{
   if remaining>128*1024||span>160{return false}
  }
 }
 s.advanced=true
 return true
}

// An input that replaces the whole screen may spend one remaining slot
// behind tiny patches. Never bypass another screen, congestion or a stall.
func(g linkGuard)inputFrame(w *frameWindow,now time.Time)bool{
 if !g.interactive(w)||w.congested||w.motion.cool>0||g.level>2{return false}
 age:=now.Sub(w.slots[w.head].sent)
 return age>=0&&age<900*time.Millisecond
}

func(w *frameWindow)allTiny()bool{
 total:=0
 for i:=0;i<w.count;i++{
  s:=w.slots[(w.head+i)%len(w.slots)]
  if !s.small||s.size>4096{return false}
  total+=s.size
 }
 return total<=12288
}

// A small scroll may exceed the ordinary preview limit by a tile row.
// Borrow at most 1 KiB only behind a stable batch, never at the tail of
// an expanded window or behind a screen refresh.
func(g linkGuard)panCredit(w *frameWindow)bool{
 if w.count<4||w.count>=6||!w.pace.expand||g.level>2||w.motion.cool>0||!g.relay||w.congested||w.pace.cooldown!=0{return false}
 age:=time.Since(w.slots[w.head].sent)
 if age<0||age>=900*time.Millisecond{return false}
 total:=0
 for i:=0;i<w.count;i++{
  s:=w.slots[(w.head+i)%len(w.slots)]
  if !s.small{return false}
  total+=s.size
 }
 return total<=16384
}
func(p video)fitsPreview(data []byte)bool{
 if len(data)<2||data[0]!='P'{return false}
 return len(data)<=4096||p.panCredit&&data[1]=='S'&&len(data)<=5120
}

// A single fresh compact banded frame already permits one more capture.
// Only change its scheduling, never the outstanding frame/byte budgets.
// In particular, a progress-promoted slot, a slow previous ACK, or a
// change in the relay guard since the send cannot enable the early check.
func(g linkGuard)compactInput(w *frameWindow,now time.Time)bool{
 if !g.enabled||!g.relay||g.level>2||w.count!=1||w.congested||
    w.pace.cooldown!=0||w.motion.cool!=0||w.motion.bad!=0||w.motion.baseline>800*time.Millisecond{return false}
 s:=w.slots[w.head]
 age:=now.Sub(s.sent)
 return s.banded&&s.motion&&!s.advanced&&!s.small&&s.size>0&&s.size<=32*1024&&
    !s.sent.Before(g.changed)&&age>=0&&age<150*time.Millisecond&&!w.blocked()&&!g.drain(w)
}

// Never advance capture past congestion control. A quiet direct path or
// relay may sample one isolated click at 4 ms. Previously this was
// restricted to relays, adding an unnecessary 30 Hz wait on direct links.
// Sustained scrolling stays capped at 60 Hz.
func inputSlot(g linkGuard,w *frameWindow,since time.Duration)time.Duration{
 return inputSlotAt(g,w,since,time.Now())
}
func inputSlotAt(g linkGuard,w *frameWindow,since time.Duration,now time.Time)time.Duration{
 if g.enabled&&g.level<=2&&since>=150*time.Millisecond&&w.count==0&&!w.congested&&w.pace.cooldown==0&&w.motion.cool==0{
  if g.level<=1&&since>=300*time.Millisecond{return 4*time.Millisecond}
  return 8*time.Millisecond
 }
 if since>=300*time.Millisecond&&g.compactInput(w,now){return 8*time.Millisecond}
 return time.Second/60
}

// Only a cheap, empty burst capture can start this retry while a frame
// is outstanding. An existing second deadline cannot start another one.
func(g linkGuard)repaintWindow(w *frameWindow,now time.Time,cost time.Duration,burst bool,pending time.Time)bool{
 return w.count==0||(!pending.IsZero()||burst&&cost<=6*time.Millisecond)&&g.compactInput(w,now)
}


// Shorten only the current capture interval. No catch-up frames, and
// custom frame rates remain authoritative. The nominal timestamp is
// anchored to the last actual capture, not to when a wake/ACK arrived.
func inputDeadline(nominal time.Time,period,slot time.Duration,automatic bool)time.Time{
 if automatic&&period>slot{return nominal.Add(slot-period)}
 return nominal
}

// A speculative capture that discovers a full-screen update rolls back
// its reference and emits no video. The existing credit gate still owns
// admission, but after it opens do not charge this discarded capture a
// second display interval. Keep explicit/custom capture rates intact.
func deferredCaptureDeadline(nominal,completed time.Time,automatic bool)time.Time{
 if automatic&&completed.Before(nominal){return completed}
 return nominal
}

// A pressed move may drag a window or select text. Do not let an older
// full-screen update keep its send slot just because the input has not
// reached the tagged mouse-up event yet. Idle cursor motion is excluded.
func repaintInput(op byte,held bool)bool{
 return op>=2&&op<=7||op==13||op==9||op==1&&held
}
