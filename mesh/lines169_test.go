package mesh

import (
    "context"
    "slices"
    "testing"
    "time"
)

// Exercise the real ticket, path settling and scoring loop with synthetic
// client submissions. Only the first baseline block differs in the control.
// With one quick block, the previous trial order must still be used.
func TestRelayLateFirst169(t *testing.T) {
    run := func(early, jitter bool) ([]homeChoice,int) {
        t.Helper()
        rows := []RelayLine{{ID:1,Code:"sea",managed:true},{ID:2,Code:"hkg",MS:75},{ID:3,Code:"tpe",MS:96}}
        codes := []string{"sea","sea","hkg","tpe"}
        ch := make(chan int,1)
        n := Node{lineCmd:ch,info:Info{Route:"Relay",HomeDERP:"sea",PeerHomeDERP:"tor"}}
        ctx,stop := context.WithTimeout(context.Background(),8*time.Second)
        defer stop()
        var attempts []homeChoice
        apply := func(c homeChoice) bool {
            attempts = append(attempts,c)
            n.mu.Lock()
            defer n.mu.Unlock()
            n.info.HomeDERP = codes[c.id]
            n.info.PeerHomeDERP,n.info.PairRegion = "tor",0
            if c.paired { n.info.PeerHomeDERP,n.info.PairRegion = codes[c.id],c.id }
            return true
        }
        done := make(chan int,1)
        go func(){
            tick := time.NewTicker(time.Millisecond)
            defer tick.Stop()
            count,paired := 0,0
            for {
                select {
                case <-ctx.Done(): done <- count;return
                case <-tick.C:
                }
                n.mu.Lock()
                id,code,pair := n.info.FrameTicket,n.info.HomeDERP,n.info.PairRegion
                n.mu.Unlock()
                if id==0 { continue }
                count++
                ms,first := 690,560
                if code=="sea" && pair==0 {
                    ms,first = 600,550
                    if early && count==1 { first=120 }
                } else if pair==3 {
                    paired++
                    ms,first = 46,34
                    if jitter && paired==4 { ms=86 }
                }
                n.ReportTimedFrame(id,ms,32028,1920,1080,2,first)
            }
        }()
        policy := routeTrialPolicy{automatic:true,settleTick:time.Millisecond}
        outcome := n.comparePathOutcome(ctx,ch,rows,"sea",homeChoice{},apply,3,true,policy)
        ended := ctx.Err()
        stop()
        count := <-done
        if ended!=nil || outcome.target==jitter || outcome.notice!="compared" || len(attempts)==0 ||
            attempts[len(attempts)-1]!=(homeChoice{3,true}) {
            t.Fatal(early,jitter,ended,outcome,attempts,rows)
        }
        for _,r := range rows {
            if r.ID==3 && r.Samples==4 && r.FrameMS==map[bool]int{false:46,true:86}[jitter] { return attempts,count }
        }
        t.Fatal("missing complete trial",rows)
        return nil,0
    }
    control,oldCount := run(true,false)
    fast,newCount := run(false,false)
    unstable,_ := run(false,true)
    if !slices.Equal(control,[]homeChoice{{2,true},{1,true},{3,false},{2,false},{3,true}}) ||
        !slices.Equal(fast,[]homeChoice{{2,true},{3,true}}) || len(unstable)<=len(fast) ||
        oldCount!=10 || newCount!=7 {
        t.Fatal(control,fast,unstable,oldCount,newCount)
    }
    t.Logf("route169 synthetic 1080p shared target, switches %d -> %d, tickets %d -> %d, four complete confirmations",len(control),len(fast),oldCount,newCount)
}

func TestRelayLateFirstLimits169(t *testing.T) {
    rows := []RelayLine{{ID:1,Code:"sea"},{ID:2,Code:"tpe",MS:140},{ID:3,Code:"hkg",MS:95},
        {ID:4,Code:"tok",MS:20},{ID:1000,Code:"hk",MS:10},{ID:5,Code:"sha",MS:0}}
    if prioritizeLateFirst(rows,"sea","tor",600,449)!=0 || prioritizeLateFirst(rows,"sea","tor",350,299)!=0 ||
        prioritizeLateFirst(rows,"sea","hkg",600,550)!=0 || rows[0].ID!=1 { t.Fatal(rows) }
    if prioritizeLateFirst(rows,"sea","tor",600,450)!=2 || rows[0].ID!=3 || rows[1].ID!=2 || rows[2].ID!=1 {
        t.Fatal("invalid probe or lost fallback",rows)
    }
}
