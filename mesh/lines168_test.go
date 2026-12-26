package mesh

import (
    "context"
    "testing"
    "time"
)

// Same four regions, both receiver-only and shared modes, real ticket loop.
// Use manual mode as the exhaustive reference. The scan fits in one batch,
// so the old automatic pass also requested every one of these frames.
func TestRelayBoundedTrials168(t *testing.T) {
    const bytesPerFrame = 32028
    run := func(automatic bool) int {
        t.Helper()
        rows := []RelayLine{{ID:1, Code:"base"}, {ID:2, Code:"margin"},
            {ID:3, Code:"target"}, {ID:4, Code:"early"}, {ID:5, Code:"jitter"}}
        ch := make(chan int,1)
        n := Node{lineCmd:ch, info:Info{HomeDERP:"base", PeerHomeDERP:"base", Route:"Relay"}}
        ctx, stop := context.WithTimeout(context.Background(),8*time.Second)
        defer stop()
        current := homeChoice{}
        apply := func(c homeChoice) bool {
            current = c
            n.mu.Lock()
            defer n.mu.Unlock()
            n.info.HomeDERP = "base"
            if c.id > 0 { n.info.HomeDERP = rows[c.id-1].Code }
            n.info.PairRegion = 0
            n.info.PeerHomeDERP = "base"
            if c.paired {
                n.info.PairRegion = c.id
                n.info.PeerHomeDERP = n.info.HomeDERP
            }
            return true
        }
        done := make(chan int,1)
        go func(){
            tick := time.NewTicker(time.Millisecond)
            defer tick.Stop()
            count := 0
            j := map[int]int{}
            for {
                select {
                case <-ctx.Done(): done <- count; return
                case <-tick.C:
                }
                n.mu.Lock()
                id, code, pair := n.info.FrameTicket, n.info.HomeDERP, n.info.PairRegion
                n.mu.Unlock()
                if id == 0 { continue }
                count++
                ms, first := 600,560
                switch code {
                case "margin":
                    // Good weighted cost, insufficient full-frame improvement.
                    ms,first = 550,200
                case "target":
                    ms,first = 46,35
                case "early":
                    // Lower cost cannot displace a confirmed sub-50 route.
                    ms,first = 51,1
                case "jitter":
                    // This route is viable until the third sample.
                    ms,first = []int{40,41,73,45}[j[pair]%4],35
                    j[pair]++
                }
                n.ReportTimedFrame(id,ms,bytesPerFrame,1920,1080,2,first)
            }
        }()
        policy := routeTrialPolicy{automatic:automatic, settleTick:time.Millisecond}
        outcome := n.comparePathOutcome(ctx,ch,rows,"base",homeChoice{},apply,4,true,policy)
        ended := ctx.Err()
        stop()
        count := <-done
        if ended!=nil || !outcome.target || current!=(homeChoice{3,false}) ||
            rows[0].Samples!=2 || rows[2].Samples!=4 || rows[2].FrameMS!=46 {
            t.Fatal(automatic,ended,outcome,current,rows)
        }
        if automatic {
            for _,i := range []int{1,3,4} {
                if rows[i].FrameMS!=0 || rows[i].Samples!=0 { t.Fatal("credited partial trial",rows[i]) }
            }
        }
        return count
    }
    full, trimmed := run(false),run(true)
    if full!=26 || trimmed!=17 { t.Fatal("unexpected ticket count",full,trimmed) }
    t.Logf("route168 synthetic 1080p exhaustive=%d automatic=%d avoidedBytes=%d sameWinner=true",full,trimmed,(full-trimmed)*bytesPerFrame)
}
