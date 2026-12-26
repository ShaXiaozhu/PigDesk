package mesh

import (
 "testing"
 "time"
)

func TestRelayBottomHeavy169(t *testing.T){
 start:=time.Now()
 var w frameWindow
 w.push(0,32028,true,start)
 w.slots[0].banded=true
 g:=linkGuard{enabled:true,relay:true,level:3}
 // Match the viewer fixture. The first 720 rows contain only 14 KiB.
 at:=start.Add(520*time.Millisecond)
 if !g.drain(&w)||g.advance(&w,deliveryNotice{at,10,7}){t.Fatal("premature progress")}
 tail:=deliveryNotice{at.Add(40*time.Millisecond),20,12}
 w.congested=true
 if g.advance(&w,tail){t.Fatal("growing queue")}
 w.congested=false
 w.motion.cool=1
 if g.advance(&w,tail){t.Fatal("decoder cooldown")}
 w.motion.cool=0
 if g.advance(&w,deliveryNotice{tail.at,31,12}){t.Fatal("stalled tail")}
 if !g.advance(&w,tail)||g.advance(&w,tail)||w.count!=1{t.Fatal("single progress credit")}
 w.push(0,32028,true,tail.at)
 if !g.drain(&w)||g.advance(&w,tail){t.Fatal("third frame")}
 w.pop(at.Add(70*time.Millisecond))
 if w.count!=1||w.slots[w.head].advanced{t.Fatal("final ACK ordering")}
 t.Log("credit169 simulated 32028 B frame: 14 KiB at 65% held, 24 KiB at 80% admitted one successor before ACK")
}
