package mesh

import (
 "bytes"
 "encoding/binary"
 "io"
 "net"
 "sync/atomic"
 "testing"
 "time"
)

func TestRelayCompactInput171(t *testing.T){
 anchor:=time.Unix(171,0)
 now:=anchor.Add(3*time.Millisecond)
 g:=linkGuard{enabled:true,relay:true,level:2}
 var w frameWindow
 w.head=len(w.slots)-1
 w.push(0,32028,true,anchor)
 w.slots[w.head].banded=true
 before:=w
 period:=time.Second/30
 nominal:=anchor.Add(period)
 slot:=inputSlotAt(g,&w,time.Second,now)
 first:=inputDeadline(nominal,period,slot,true)
 oldFirst:=inputDeadline(nominal,period,time.Second/60,true)
 if first.Sub(anchor)!=8*time.Millisecond||inputDeadline(nominal,period,slot,false)!=nominal||
    !g.repaintWindow(&w,first,4*time.Millisecond,true,time.Time{}){t.Fatal("automatic isolated input")}
 retry,pending:=repaintCheck(first,period,4*time.Millisecond,true,time.Time{})
 if retry!=first.Add(time.Second/120)||!g.repaintWindow(&w,retry,3*time.Millisecond,false,pending){t.Fatal("missing check")}
 last,again:=repaintCheck(retry,period,3*time.Millisecond,false,pending)
 if last!=pending||!again.IsZero()||w!=before{t.Fatal("retry chain or credit mutation")}
 t.Logf("input171 deterministic 30 Hz, 32028 bytes unacknowledged: first capture %v -> %v, after empty capture %v -> %v",oldFirst.Sub(anchor),first.Sub(anchor),oldFirst.Add(period).Sub(anchor),retry.Sub(anchor))
 if g.repaintWindow(&w,now,7*time.Millisecond,true,time.Time{})||g.repaintWindow(&w,now,2*time.Millisecond,false,time.Time{})||
    inputSlotAt(g,&w,299*time.Millisecond,now)!=time.Second/60{t.Fatal("expensive or sustained input")}
 reject:=func(name string,guard linkGuard,q frameWindow,at time.Time){
  t.Helper()
  if inputSlotAt(guard,&q,time.Second,at)!=time.Second/60||guard.repaintWindow(&q,at,time.Millisecond,true,time.Time{}){
   t.Fatal("unsafe burst",name)
  }
 }
 reject("stale",g,w,anchor.Add(150*time.Millisecond))
 reject("future",g,w,anchor.Add(-time.Millisecond))
 bad:=g;bad.level=3;reject("slow relay",bad,w,now)
 bad=g;bad.relay=false;reject("not relay",bad,w,now)
 bad=g;bad.enabled=false;reject("disabled",bad,w,now)
 bad=g;bad.changed=now;reject("route changed",bad,w,now)
 q:=w;q.slots[q.head].size=32769;reject("oversize",g,q,now)
 q=w;q.slots[q.head].advanced=true;reject("progress",g,q,now)
 q=w;q.slots[q.head].banded=false;reject("untimed image",g,q,now)
 q=w;q.motion.baseline=time.Second;reject("stalled",g,q,now)
 q=w;q.motion.cool=1;reject("motion cooldown",g,q,now)
 q=w;q.motion.bad=1;reject("declining",g,q,now)
 q=w;q.pace.cooldown=1;reject("patch cooldown",g,q,now)
 q=w;q.congested=true;reject("growing",g,q,now)
 w.push(8,1024,true,now)
 reject("two frames",g,w,now)
 if !g.drain(&w)||w.count!=2{t.Fatal("lost drain")}
 w.pop(anchor.Add(80*time.Millisecond))
 if w.count!=1||w.head!=0||!w.slots[0].small{t.Fatal("ACK order")}
}

// Production parser and cadence, with the first ACK withheld. Only
// the deterministic test asserts timing: hosted clocks and scheduler
// latency can vary. No desktop or input device is accessed here.
func TestRelayCompactStream171(t *testing.T){
 if list,_:=screens();len(list)>0{
  p,_:=(options{fast:true}).resolve(list,profiles[2])
  if p.width*p.height<480000||p.height<256{t.Skip("small display")}
 }
 a,b:=net.Pipe()
 defer b.Close()
 b.SetDeadline(time.Now().Add(6*time.Second))
 n:=&Node{configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{a:"pc"}}
 var clicked atomic.Bool
 var initialized,checked bool
 times:=make(chan time.Time,2)
 go n.stream(a,a,"pc",nil,func(p video)[]byte{
  if !initialized{
   initialized=true
   if p.bands==nil{return nil}
   p.bands.pixels=bytes.Repeat([]byte{241,240,230,255},p.width*p.height)
   return []byte{'P','B'}
  }
  if !clicked.Load(){return []byte{}}
  if p.deferred!=nil||p.bands==nil{return nil}
  select{case times<-time.Now():default:}
  if !checked{checked=true;return []byte{}}
  return []byte{2}
 },func(op byte,x,y uint16){if op==3{clicked.Store(true)}})
 read:=func(size int)[]byte{
  data:=make([]byte,size)
  if _,err:=io.ReadFull(b,data);err!=nil{t.Fatal(err)}
  return data
 }
 greeting:=read(49)
 go b.Write(append(greeting[17:],12,0,0,252,63,12,254,4,0,25,10,2,0,0,1))
 if read(1)[0]!=1{t.Fatal("handshake")}
 var start time.Time
 size:=0
 for i:=0;i<32;i++{
  h:=binary.BigEndian.Uint32(read(4))
  data:=read(int(h&0xffffff))
  switch h>>24{
  case 12,13,20:
   size+=len(data)+4
   if start.IsZero(){
    start=time.Now()
    if _,err:=b.Write([]byte{3,0,0,0,0});err!=nil{t.Fatal(err)}
   }
  case 0:
   if start.IsZero()||size>32768||len(data)!=1||data[0]!=2||len(times)!=2{t.Fatal("compact capture",size)}
   first,retry:=<-times,<-times
   t.Logf("input171 synthetic pipe: held %d-byte frame ACK, click to empty capture %v, retry %v",size,first.Sub(start),retry.Sub(start))
   return
  }
 }
 t.Fatal("no successor")
}
