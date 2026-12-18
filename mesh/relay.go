package mesh

import (
 "encoding/binary"
 "time"
)

// A separate absolute delay guard survives idle frames and long send gaps.
// Only use elapsed time measured on the host. A late consumer of a queued
// ACK must not turn a timely ACK into a slow-link sample.
type linkGuard struct{
 level,healthy int
 changed time.Time
 enabled,relay bool
}

func(g *linkGuard) configure(enabled,relay bool,now time.Time){
 if !enabled{*g=linkGuard{};return}
 if relay&&!g.relay&&g.level==0{
  g.level=2;g.changed=now;g.healthy=0
 }
 g.enabled=true;g.relay=relay
}
func(g *linkGuard) observe(sent,ack time.Time,size int){
 if !g.enabled||ack.Before(sent)||ack.Before(g.changed){return}
 elapsed:=ack.Sub(sent)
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

func(g linkGuard) apply(p *video,layout []byte){
 if !g.enabled||!p.patch||!p.adaptive||p.avc||g.level==0{return}
 edge:=[5]int{0,1280,960,768,640}[g.level]
 p.quality=min(p.quality,[5]int{0,55,46,39,34}[g.level])
 if longest:=max(p.width,p.height);longest>edge{
  p.width=max(2,p.width*edge/longest)
  p.height=max(2,p.height*edge/longest)
  binary.BigEndian.PutUint16(layout[2:4],uint16(p.width))
  binary.BigEndian.PutUint16(layout[4:6],uint16(p.height))
 }
}
func(g linkGuard) drain(w *frameWindow)bool{
 if !g.enabled||g.level==0||w.count==0{return false}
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
