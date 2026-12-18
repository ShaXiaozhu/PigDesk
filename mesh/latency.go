package mesh

import (
 "bytes"
 "image"
 "time"
)

// Compare whole rows first. Only inspect the changed rows at MCU granularity.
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
  for x:=0;x<left;x+=16{
   i,j:=off+x*4,off+min(w,x+16)*4
   if !bytes.Equal(a[i:j],b[i:j]){left=x;break}
  }
  for x:=(w-1)&^15;x>=right;x-=16{
   i,j:=off+x*4,off+min(w,x+16)*4
   if !bytes.Equal(a[i:j],b[i:j]){right=min(x+16,w);break}
  }
  if left==0&&right==w{break}
 }
 return image.Rect(left,top&^15,right,min(h,(bottom+15)&^15))
}

// Backpressure is measured at the frame credit gate, not from an ICMP ping.
type pressure struct{ level,slow,good int }
func(q *pressure) observe(wait,period time.Duration){
 if wait>period/2{
  q.good=0;q.slow++
  if q.slow>=3{q.level=min(4,q.level+1);q.slow=0}
 }else if wait<period/6{
  q.slow=0;q.good++
  if q.good>=24{q.level=max(0,q.level-1);q.good=0}
 }else{q.slow=0;q.good=0}
}
func(q pressure) quality(base int)int{return min(base,max(32,base-9*q.level))}

// Only small ordered JPEG regions get extra
// credits. Never skip a region: every subsequent delta depends on it.
type frameWindow struct {
 slots [4]struct{ small,heavy bool; sent time.Time }
 head,count int
 pace patchPace
}
func(w *frameWindow) push(kind byte,size int,adaptive bool,sent time.Time){
 slot:=&w.slots[(w.head+w.count)%len(w.slots)]
 slot.sent=sent
 slot.small=kind==8 && size<=8192
 slot.heavy=adaptive && size>12000
 w.count++
}
func(w *frameWindow) blocked()bool{
 if w.count<2{return false}
 if !w.pace.expand || w.count>=len(w.slots){return true}
 for i:=0;i<w.count;i++{
  if !w.slots[(w.head+i)%len(w.slots)].small{return true}
 }
 return false
}
func(w *frameWindow) pop(at time.Time)bool{
 slot:=w.slots[w.head]
 w.pace.observe(slot.small,slot.sent,at)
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
