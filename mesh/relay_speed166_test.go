package mesh

import (
    "bytes"
    "context"
    "slices"
    "testing"
    "time"
)

func TestRelayInkRuns166(t *testing.T) {
    pixels:=editorVideo().bands.pixels
    for _,shape:=range [][3]int{{1920,48,0},{1920,240,48},{1919,48,0}} {
        w,h,y:=shape[0],shape[1],shape[2]
        src:=bytes.Clone(pixels[y*w*4:(y+h)*w*4])
        cfg:=inkWriter{vertical:true,planar:true,fastMasks:true}
        a,b:=cfg,cfg
        var old,next []int64
        for i:=0;i<32;i++ {
            var left,right []byte
            for j:=0;j<2;j++ {
                start:=time.Now()
                if (i+j)%2==0 {
                    left=a.encodeRuns(src,w,h,y,false)
                    if i!=0 { old=append(old,time.Since(start).Microseconds()) }
                } else {
                    right=b.encode(src,w,h,y)
                    if i!=0 { next=append(next,time.Since(start).Microseconds()) }
                }
            }
            if !bytes.Equal(left,right) { t.Fatal("wire mismatch",shape) }
            if i==0 {
                dst:=make([]byte,len(src))
                if len(right)==0||!DecodeInk(right,dst)||!bytes.Equal(dst,src){ t.Fatal("roundtrip",shape) }
            }
        }
        slices.Sort(old)
        slices.Sort(next)
        t.Logf("speed166 shape=%v medianUs scalar=%d grouped=%d",shape,old[15],next[15])
        src[len(src)-5]=0
        if b.encode(src,w,h,y)!=nil { t.Fatal("alpha",shape) }
    }
}

func TestRelayStable166(t *testing.T) {
    rows:=[]RelayLine{{ID:1,Code:"sea"},{ID:2,Code:"hkg",MS:24}}
    ch:=make(chan int,1)
    n:=Node{lineCmd:ch,info:Info{HomeDERP:"sea",PeerHomeDERP:"sea",Route:"Relay"}}
    ctx,cancel:=context.WithTimeout(context.Background(),2*time.Second)
    done:=make(chan struct{})
    go func(){
        defer close(done)
        tick:=time.NewTicker(time.Millisecond)
        defer tick.Stop()
        for {
            select {
            case <-ctx.Done():return
            case <-tick.C:
                n.mu.Lock()
                ticket:=n.info.FrameTicket
                n.mu.Unlock()
                if ticket!=0 { n.ReportTimedFrame(ticket,49,32028,1920,1080,2,40) }
            }
        }
    }()
    switches:=0
    apply:=func(c homeChoice)bool{switches++;return false}
    result:=n.comparePathOutcome(ctx,ch,rows,"sea",homeChoice{},apply,1,true,routeTrialPolicy{automatic:true,settleTick:time.Millisecond})
    cancel()
    <-done
    if !result.target||switches!=0||rows[0].Samples!=4 { t.Fatal(result,switches,rows) }
}
