package mesh

import (
 "context"
 "net/netip"
 "testing"
 "time"

 "tailscale.com/ipn/ipnstate"
 "tailscale.com/tailcfg"
)

func TestRelayPathRecovery(t *testing.T){
 var h pathHealth
 at:=time.Unix(500,0)
 slow:=&ipnstate.PingResult{DERPRegionID:7,DERPRegionCode:"tok",LatencySeconds:1.718}
 fast:=&ipnstate.PingResult{DERPRegionID:1,LatencySeconds:.12}
 direct:=&ipnstate.PingResult{Endpoint:"endpoint",LatencySeconds:.01}
 for i:=0;i<10;i++{
  if _,trigger:=h.observe(at,fast,nil);trigger{t.Fatal("healthy relay")}
 }
 if delay,trigger:=h.observe(at,slow,nil);trigger||delay>2*time.Second{t.Fatal("slow outlier")}
 if _,trigger:=h.observe(at,fast,nil);trigger{t.Fatal("outlier not cleared")}
 if _,trigger:=h.observe(at,slow,nil);trigger{t.Fatal("first sample")}
 if delay,trigger:=h.observe(at.Add(2*time.Second),slow,nil);!trigger||delay!=time.Second{t.Fatal("missed persistent high RTT")}
 for i:=3;i<62;i++{
  if _,trigger:=h.observe(at.Add(time.Duration(i)*time.Second),nil,context.DeadlineExceeded);trigger{t.Fatal("cooldown")}
 }
 if _,trigger:=h.observe(at.Add(62*time.Second),nil,context.DeadlineExceeded);!trigger||h.backoff!=2*time.Minute{t.Fatal("backoff")}
 if delay,trigger:=h.observe(at,direct,nil);trigger||delay!=15*time.Second||h.slow!=0{t.Fatal("direct")}
 if regionLabel(slow)!="tok"||regionLabel(direct)!=""||regionLabel(&ipnstate.PingResult{DERPRegionID:1,DERPRegionCode:"1.2.3.4"})!=""{t.Fatal("region disclosure")}
 t.Log("stable path 20s interval, slow relay confirmation <=2s, post-refresh 1s, capped retries")
}

func TestRelayPathWake(t *testing.T){
 n:=&Node{epoch:5,info:Info{Selected:"pc",Route:"Direct"}}
 calls:=make(chan struct{},3)
 ping:=func(ctx context.Context,ip netip.Addr,typ tailcfg.PingType)(*ipnstate.PingResult,error){
  select{case calls<-struct{}{}:case <-ctx.Done():}
  return &ipnstate.PingResult{Endpoint:"endpoint",LatencySeconds:.03},nil
 }
 stop:=n.startPath(context.Background(),"100.64.0.2:32118","pc",5,ping)
 defer stop()
 select{case <-calls:case <-time.After(time.Second):t.Fatal("initial probe")}
 start:=time.Now()
 n.mu.Lock()
 n.setRouteLocked("Relay")
 n.setRouteLocked("Relay")
 n.mu.Unlock()
 select{case <-calls:t.Logf("route fallback wake=%v",time.Since(start));case <-time.After(time.Second):t.Fatal("direct sleep not interrupted")}
}
