package mesh

import (
    "context"
    "testing"
    "time"
)

func TestRelayDetour164(t *testing.T) {
    for _, tc := range []struct {
        peer string
        baseline, probe int
        shared bool
    }{
        {"sea", 675, 90, true},
        {"tor", 527, 120, true},
        {"sea", 120, 90, false},
        {"sea", 675, 380, false},
        {"tok", 675, 90, false},
    } {
        rows := []RelayLine{{ID:1,Code:tc.peer}, {ID:2,Code:"hkg",MS:tc.probe}}
        ch := make(chan int, 1)
        n := Node{lineCmd: ch, info:Info{Route:"Relay",HomeDERP:tc.peer,PeerHomeDERP:tc.peer}}
        ctx,cancel := context.WithTimeout(context.Background(),2*time.Second)
        done:=make(chan struct{})
        go func(){
            defer close(done)
            tick:=time.NewTicker(time.Millisecond)
            defer tick.Stop()
            for {
                select {
                case <-ctx.Done(): return
                case <-tick.C:
                    n.mu.Lock()
                    ticket:=n.info.FrameTicket
                    n.mu.Unlock()
                    if ticket!=0 { n.ReportTimedFrame(ticket,tc.baseline,100000,1920,1080,2,80) }
                }
            }
        }()
        var modes []homeChoice
        apply:=func(c homeChoice)bool{
            if c.id!=0 { modes=append(modes,c); return false }
            return true
        }
        result:=n.comparePathOutcome(ctx,ch,rows,tc.peer,homeChoice{},apply,1,true,routeTrialPolicy{automatic:true})
        cancel()
        <-done
        if len(modes)!=2 || modes[0]!=(homeChoice{2,tc.shared}) || modes[1]!=(homeChoice{2,!tc.shared}) || result.notice!="unchanged" {
            t.Fatalf("case %+v modes %+v result %+v",tc,modes,result)
        }
    }
}

func TestRelayRecoveryAfterStall164(t *testing.T) {
    now := time.Unix(100,0)
    var g linkGuard
    g.configure(true,true,now)
    sample:=func(ms,size int){
        ack:=now.Add(time.Duration(ms)*time.Millisecond)
        g.observe(now,ack,size)
        now=ack.Add(100*time.Millisecond)
    }
    sample(6505,200000)
    for i:=0;i<6;i++ { sample(675,512) }
    if g.level!=4 { t.Fatal("cursor ACK relaxed guard") }
    for _,ms:=range []int{510,560,610,660,710,760,810} { sample(ms,32768) }
    if g.level!=4 { t.Fatal("growing queue relaxed guard") }
    for _,want:=range []int{3,2,2} {
        for _,ms:=range []int{675,689,682,673,677} { sample(ms,32768) }
        if g.level!=want { t.Fatalf("got level %d, want %d",g.level,want) }
    }
    var w frameWindow
    w.push(0,32768,true,now)
    if g.drain(&w) { t.Fatal("stable relay still blocks on one 32 KiB frame") }
    sample(3600,32768)
    if g.level!=4 || !g.drain(&w) { t.Fatal("new stall must immediately restore the strict budget") }
}
