package mesh

import (
 "context"
 "net/netip"
 "net/http/httptest"
 "net/http"
 "os"
 "tailscale.com/tsnet"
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

func TestRelayHandoff(t *testing.T){
 var s linkSnapshot
 wifi:=map[string]bool{"wifi/v4":true,"wifi/v6":true}
 cell:=map[string]bool{"cell/v6":true}
 if s.changed(wifi)||s.changed(nil)||s.changed(wifi)||!s.changed(cell)||s.changed(cell){t.Fatal("handoff")}
 if s.changed(map[string]bool{})||!s.changed(cell){t.Fatal("resume")}
 alert:=pathAlert{wake:make(chan struct{},1)}
 at:=time.Now()
 alert.observe(at,at.Add(899*time.Millisecond))
 if len(alert.wake)!=0{t.Fatal("premature wake")}
 alert.observe(at,at.Add(7*time.Second))
 if len(alert.wake)!=1{t.Fatal("no wake")}
 <-alert.wake
 alert.observe(at,at.Add(8*time.Second))
 if len(alert.wake)!=0{t.Fatal("burst")}
}

// Exercise the pinned SDK's embedded LocalAPI without credentials,
// production control servers or joining a tailnet.
func TestRelayEmbeddedDiscovery(t *testing.T){
 if os.Getenv("PIGDESK_LAB")!="1"{t.Skip("isolated lab only")}
 t.Setenv("TS_AUTHKEY","")
 t.Setenv("TS_LOGS_DIR",t.TempDir())
 t.Setenv("TS_NO_LOGS_NO_SUPPORT","true")
 mock:=httptest.NewServer(http.NotFoundHandler())
 defer mock.Close()
 quiet:=func(string,...any){}
 s:=&tsnet.Server{Dir:t.TempDir(),Ephemeral:true,ControlURL:mock.URL,Hostname:"pigdesk-lab",Logf:quiet,UserLogf:quiet}
 if err:=s.Start();err!=nil{t.Fatal(err)}
 defer s.Close()
 n:=Node{server:s}
 ctx,cancel:=context.WithTimeout(context.Background(),4*time.Second)
 defer cancel()
 if !n.refreshNetwork(ctx){t.Fatal("discovery action unavailable")}
 lc,err:=s.LocalClient();if err!=nil{t.Fatal(err)}
 for _,id:=range []int{7,0}{if err:=preferLine(ctx,lc,id);err!=nil{t.Fatal(err)}}
 t.Log("preference and automatic reset accepted")
 if n.refreshNetwork(ctx){t.Fatal("duplicate refresh")}
 t.Log("embedded tsnet accepted restun and suppressed duplicate")
}

func TestRelayLineChoice(t *testing.T){
 dm:=&tailcfg.DERPMap{Regions:map[int]*tailcfg.DERPRegion{}}
 for i,h:=range []string{"derp7e.tailscale.com","derp1f.tailscale.com","derp7e.tailscale.com.invalid","localhost","derp1.tailscale.com"}{
  dm.Regions[i+1]=&tailcfg.DERPRegion{RegionID:i+1,NoMeasureNoHome:i==4,Nodes:[]*tailcfg.DERPNode{{HostName:h}}}
 }
 rows:=relayLines(dm)
 if len(rows)!=2{t.Fatal(rows)}
 rows[0].Code="tok";rows[1].Code="nyc"
 rows[0].MS=70;rows[1].MS=200
 if betterLine(rows,"nyc")!=1||betterLine(rows,"tok")!=0||betterLine(rows,"")!=0{t.Fatal(rows)}
 rows[1].MS=90
 if betterLine(rows,"nyc")!=0{t.Fatal("jitter")}
 n:=Node{lineCmd:make(chan int,1),info:Info{Route:"Relay",ManualLine:1}}
 if n.Line(-3)||!n.Line(0)||n.Line(0){t.Fatal("manual override or busy")}
 if os.Getenv("PIGDESK_LAB")=="1"{
  testLines(context.Background(),rows)
  for _,r:=range rows{t.Logf("public line %s warm ms=%d",r.Code,r.MS)}
 }
}

func TestRelayTrial(t *testing.T){
 now:=time.Now()
 for _,tc:=range []struct{samples []int;keep bool}{
  {[]int{120,450,190},true},{[]int{399,398,360},false},{[]int{0,0,1},false},
 }{
  trial:=lineTrial{start:now,baseline:400,code:"tok"}
  if done,_:=trial.done(now,"tok",50);done||trial.count!=0{t.Fatal("early")}
  for i,ms:=range tc.samples{
   done,keep:=trial.done(now.Add(time.Duration(7+i)*time.Second),"tok",ms)
   if done!=(i==2)||done&&keep!=tc.keep{t.Fatal(tc)}
  }
 }
 trial:=lineTrial{start:now,baseline:400,code:"tok"}
 if done,keep:=trial.done(now.Add(time.Minute),"sin",60);!done||keep{t.Fatal("no switch")}
}
