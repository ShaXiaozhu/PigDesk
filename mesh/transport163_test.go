package mesh

import (
 "encoding/binary"
 "io"
 "net"
 "sync/atomic"
 "testing"
 "time"
)

func TestDirectInputDeadline163(t *testing.T){
 now:=time.Unix(1,0)
 period:=time.Second/30
 next:=now.Add(period)
 g:=linkGuard{enabled:true}
 var w frameWindow
 for _,sample:=range []struct{
  since,want time.Duration
 }{{time.Second,4*time.Millisecond},{200*time.Millisecond,8*time.Millisecond},{100*time.Millisecond,time.Second/60}}{
  slot:=inputSlot(g,&w,sample.since)
  if slot!=sample.want||!inputDeadline(next,period,slot,true).Equal(now.Add(sample.want)){
   t.Fatal("direct input not scheduled",sample,slot)
  }
  if !inputDeadline(next,period,slot,false).Equal(next){t.Fatal("custom fps ignored")}
 }
 w.push(0,34265,true,now)
 if inputSlot(g,&w,time.Second)!=time.Second/60{t.Fatal("outstanding frame allowed cold burst")}
 w.pop(now.Add(25*time.Millisecond))
 if inputSlot(g,&w,time.Second)!=4*time.Millisecond{t.Fatal("delivered frame still charged")}
 w.congested=true
 if inputSlot(g,&w,time.Second)!=time.Second/60{t.Fatal("congestion bypass")}
 g.enabled=false;w.congested=false
 if inputSlot(g,&w,time.Second)!=time.Second/60{t.Fatal("opt out")}
}

// Real stream scheduling with the production parser, input callback and
// ACK path. Nothing depends on a wall-clock pass threshold in hosted CI;
// report observed latency separately from the deterministic gate test.
func TestDirectInputStream163(t *testing.T){
 for _,op:=range []byte{2,3}{
  name:="press"
  if op==3{name="release"}
  t.Run(name,func(t *testing.T){directInputStream163(t,op)})
 }
}
func directInputStream163(t *testing.T,op byte){
 a,b:=net.Pipe()
 defer b.Close()
 b.SetDeadline(time.Now().Add(5*time.Second))
 n:=&Node{configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{a:"pc"}}
 var clicked atomic.Bool
 reached:=make(chan time.Time,1)
 first:=true
 go n.stream(a,a,"pc",nil,func(p video)[]byte{
  if first{first=false;return []byte{1}}
  if clicked.Swap(false){
   select{case reached<-time.Now():default:}
   return []byte{2}
  }
  return []byte{}
 },func(event byte,x,y uint16){if event==op{clicked.Store(true)}})
 read:=func(size int)[]byte{
  data:=make([]byte,size)
  if _,e:=io.ReadFull(b,data);e!=nil{t.Fatal(e)}
  return data
 }
 greeting:=read(49)
 go b.Write(append(greeting[17:],12,0,0,188,63,10,2,0,0,1))
 if read(1)[0]!=1{t.Fatal("handshake")}
 start:=time.Time{}
 for i:=0;i<16;i++{
  h:=binary.BigEndian.Uint32(read(4))
  data:=read(int(h&0xffffff))
  if h>>24!=0||len(data)!=1{continue}
  if data[0]==1{
   start=time.Now()
   // The previous frame is delivered while the 30 Hz cadence is
   // active, then the click arrives on the same ordered channel.
   if _,e:=b.Write([]byte{0,0,0,0,0,op,0,0,0,0});e!=nil{t.Fatal(e)}
  }else if data[0]==2{
   if start.IsZero(){t.Fatal("unexpected full frame")}
   select{case captured:=<-reached:t.Logf("direct163: click to capture %v, full synthetic wire received %v",captured.Sub(start),time.Since(start));default:t.Fatal("missing capture")}
   return
  }
 }
 t.Fatal("no input frame")
}


func TestLowLatencyMotionCredit163(t *testing.T){
 for _,c:=range []struct{
  baseline,gap time.Duration
  want int
 }{{8*time.Millisecond,16*time.Millisecond,2},{20*time.Millisecond,16*time.Millisecond,3},
   {40*time.Millisecond,33*time.Millisecond,3},{200*time.Millisecond,16*time.Millisecond,6},
   {0,16*time.Millisecond,6},{20*time.Millisecond,0,6}}{
  if got:=motionCreditLimit(c.baseline,c.gap);got!=c.want{t.Fatal("credit",c,got)}
 }
 start:=time.Unix(1,0)
 var p motionPace
 // Repeated overlapping observations: 20 ms healthy elapsed and 16 ms
 // spacing. Never expand the window past what the low delay path needs.
 for i:=0;i<20;i++{
  sent:=start.Add(time.Duration(i)*16*time.Millisecond)
  if p.observe(sent,sent.Add(20*time.Millisecond)){t.Fatal("false congestion")}
 }
 if p.limit!=3{t.Fatal("low-delay credit depth",p.limit)}
}
