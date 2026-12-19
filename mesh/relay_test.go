package mesh

import (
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

func TestRelayInputReserve(t *testing.T){
 g:=linkGuard{enabled:true,relay:true,level:4}
 var w frameWindow
 for i:=0;i<4;i++{w.push(8,1024,true,time.Now())}
 if !g.interactive(&w){t.Fatal("input blocked")}
 w.pace.cooldown=1
 if g.interactive(&w){t.Fatal("queue growing")}
 w.pace.cooldown=0
 w.push(8,4096,true,time.Now())
 if !g.interactive(&w){t.Fatal("last slot")}
 w.push(8,1,true,time.Now())
 if g.interactive(&w){t.Fatal("overflow")}
 w.pop(time.Now())
 w.slots[1].size=4096
 if g.interactive(&w){t.Fatal("past byte ceiling")}
 w=frameWindow{}
 w.push(0,50000,true,time.Now())
 if g.interactive(&w){t.Fatal("full screen pending")}
}

func TestRelaySuddenStall(t *testing.T){
 now:=time.Now()
 var w frameWindow
 w.push(0,190870,true,now)
 w.slots[0].banded=true
 g:=linkGuard{relay:true,enabled:true}
 if !g.drain(&w)||!g.preview(&w){t.Fatal("large pending refresh must allow only speculative patch")}
 if g.advance(&w,deliveryNotice{now.Add(10*time.Second),20,51}){t.Fatal("stalled frame admitted another full frame")}
 if !g.advance(&w,deliveryNotice{now.Add(120*time.Millisecond),15,51}){t.Fatal("lost healthy overlap")}
 g.relay=false
 if g.drain(&w){t.Fatal("direct path changed")}
}
