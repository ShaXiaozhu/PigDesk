package mesh

import (
 "bytes"
 "image"
 "time"
)

// Compare whole rows first, then whole known-equal prefixes/suffixes.
// Inspect individual MCUs only when those exact comparisons reveal a difference.
// Align to 16 pixels so JPEG chroma blocks line up with the previous full frame.
func damage(a,b []byte,w,h int)image.Rectangle{
 full:=image.Rect(0,0,w,h)
 if w<=0||h<=0||len(a)!=w*h*4||len(b)!=len(a){return full}
 stride:=4*w
 same:=func(y int)bool{return bytes.Equal(a[y*stride:(y+1)*stride],b[y*stride:(y+1)*stride])}
 top,bottom:=0,h
 for top<h&&same(top){top++}
 if top==h{return image.Rectangle{}}
 for bottom>top&&same(bottom-1){bottom--}
 left,right:=w,0
 for y:=top;y<bottom;y++{
  off:=y*stride
  // A full-row scan is unnecessary once the prefix/suffix are known.
  // The initial row already contains a difference.
  if left>0&&(left==w||!bytes.Equal(a[off:off+left*4],b[off:off+left*4])){
   for x:=0;x<left;x+=16{
    i,j:=off+x*4,off+min(w,x+16)*4
    if !bytes.Equal(a[i:j],b[i:j]){left=x;break}
   }
  }
  if right<w&&(right==0||!bytes.Equal(a[off+right*4:off+stride],b[off+right*4:off+stride])){
   for x:=(w-1)&^15;x>=right;x-=16{
    i,j:=off+x*4,off+min(w,x+16)*4
    if !bytes.Equal(a[i:j],b[i:j]){right=min(x+16,w);break}
   }
  }
  if left==0&&right==w{break}
 }
 return image.Rect(left,top&^15,right,min(h,(bottom+15)&^15))
}

// Never skip a region or a compressed reference frame. Bound both bytes and frames.
type frameWindow struct {
 slots [16]struct{ small,heavy,motion,banded,advanced bool; sent time.Time; size int }
 motion motionPace
 congested bool
 head,count int
 pace patchPace
}
func(w *frameWindow) push(kind byte,size int,adaptive bool,sent time.Time){
 slot:=&w.slots[(w.head+w.count)%len(w.slots)]
 slot.banded,slot.advanced=false,false
 slot.sent=sent
 slot.size=size
 slot.motion=adaptive&&(kind==0||kind==4||kind==8||kind==9||kind==11)&&size<=128*1024
 slot.small=(kind==8||kind==9||kind==11) && size<=8192
 slot.heavy=adaptive && kind!=4 && size>12000
 w.count++
}
func(w *frameWindow) blocked()bool{
 if w.count<2{return false}
 if w.count>=6{return true}
 tiny,eligible,total:=true,true,0
 for i:=0;i<w.count;i++{
  slot:=w.slots[(w.head+i)%len(w.slots)]
  tiny=tiny&&slot.small
  eligible=eligible&&slot.motion
  total+=slot.size
 }
 if tiny{return !w.pace.expand||w.count>=4}
 return !eligible||w.count>=w.motion.limit||total>=320*1024
}
func(w *frameWindow) pop(at time.Time)bool{
 slot:=w.slots[w.head]
 w.pace.observe(slot.small,slot.sent,at)
 w.congested=false
 if (slot.motion||slot.heavy)&&!slot.small{
  w.congested=w.motion.observe(slot.sent,at)
 }else if !slot.small{
  w.motion=motionPace{}
 }
 w.head=(w.head+1)%len(w.slots)
 w.count--
 return slot.heavy
}

// Compare overlapping sends only. A long pause waiting for a credit is
// propagation time, whereas widening ACK gaps indicate a growing queue.
type patchPace struct{
 sent,ack time.Time
 expand bool
 cooldown int
}
func(p *patchPace)observe(small bool,sent,ack time.Time){
 if !small{*p=patchPace{cooldown:p.cooldown};return}
 if !p.sent.IsZero() && sent.Before(p.ack){
  gap:=sent.Sub(p.sent)
  arrival:=ack.Sub(p.ack)
  if arrival>gap+max(5*time.Millisecond,gap/4){
   p.expand=false
   p.cooldown=8
  }else if p.cooldown>0{
   p.cooldown--
  }else if gap>0 && gap<=50*time.Millisecond && arrival>0{
   p.expand=true
  }
 }else if sent.Sub(p.sent)>500*time.Millisecond{p.expand=false}
 p.sent,p.ack=sent,ack
}

// Estimate whether frames are backing up from the difference between
// send and ACK spacing. Propagation delay alone is not congestion.
type motionPace struct{
 sent,ack,baselineAt time.Time
 baseline time.Duration
 limit,good,cool,bad int
}
func(p *motionPace) observe(sent,ack time.Time)bool{
 elapsed:=ack.Sub(sent)
 if elapsed<=0{return false}
 gap:=sent.Sub(p.sent)
 if p.sent.IsZero()||gap>time.Second{
  *p=motionPace{sent:sent,ack:ack,baseline:elapsed,baselineAt:ack,limit:2}
  return false
 }
 if elapsed<p.baseline||ack.Sub(p.baselineAt)>8*time.Second{
  p.baseline=elapsed;p.baselineAt=ack
 }
 arrival:=ack.Sub(p.ack)
 overlapping:=sent.Before(p.ack)
 p.sent,p.ack=sent,ack
 growing:=overlapping&&arrival>gap+max(8*time.Millisecond,gap/3)
 stalled:=elapsed>p.baseline+max(35*time.Millisecond,p.baseline/3)
 if growing||stalled{
  p.limit=2;p.cool=8;p.good=0
  p.bad=min(4,p.bad+1)
  return true
 }
 if p.cool>0{p.cool--;return false}
 p.bad=0
 // A low-latency control path needs just enough credits to cover the
 // measured ACK round trip at the current cadence. Cap speculative
 // frames on this class of links; six queued desktop frames can erase
 // their latency advantage. Keep the original ceiling for longer paths.
 limit:=motionCreditLimit(p.baseline,gap)
 p.limit=min(p.limit,limit)
 if overlapping&&gap>0&&gap<=60*time.Millisecond&&arrival>0&&arrival<=gap+4*time.Millisecond{
  p.good++
  if p.good>=2{p.limit=min(limit,p.limit+1);p.good=0}
 }
 return false
}


// Round up the observed propagation/serialization/decode span plus
// one sender slot. Use only plausible samples and an explicit 2..6 cap.
func motionCreditLimit(baseline,gap time.Duration)int{
 if baseline<=0||baseline>50*time.Millisecond||gap<=0||gap>60*time.Millisecond{return 6}
 return min(6,max(2,1+int((baseline+gap-1)/gap)))
}
