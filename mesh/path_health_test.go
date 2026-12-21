package mesh

import (
 "context"
 "encoding/json"
 "io"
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
 n:=Node{lineCmd:make(chan int,1),info:Info{Route:"Relay",ManualLine:1}}
 if n.Line(-3)||!n.Line(0)||n.Line(0){t.Fatal("manual override or busy")}
 if os.Getenv("PIGDESK_LAB")=="1"{
  testLines(context.Background(),rows)
  for _,r:=range rows{t.Logf("public line %s warm ms=%d",r.Code,r.MS)}
 }
}

func TestRelayTrial(t *testing.T){
 if routeCost(50,190)<=routeCost(195,200){t.Fatal("unstable result won")}
 if !frameWins(500,340)||frameWins(500,480)||frameWins(1000,940)||frameWins(500,0){t.Fatal("margin")}
 a:=frameReply{300,100000,1920,1080,2,160}
 b:=a;b.size=70000
 if comparableFrame(a,b){t.Fatal("smaller payload")}
 b=a;b.q++
 if comparableFrame(a,b){t.Fatal("quality")}
 // The fastest HTTPS region loses to a slower local region on complete frames.
 rows:=[]RelayLine{{ID:1,Code:"a",MS:5},{ID:2,Code:"b",MS:75},{ID:3,Code:"c",MS:120},{ID:4,Code:"d",MS:130},{ID:5,Code:"e",MS:140}}
 ch:=make(chan int,1)
 n:=Node{lineCmd:ch,info:Info{HomeDERP:"c",Route:"Relay"}}
 ctx,stop:=context.WithTimeout(context.Background(),16*time.Second);defer stop()
 go func(){
  ticker:=time.NewTicker(5*time.Millisecond);defer ticker.Stop()
  for{
   select{case <-ctx.Done():return;case <-ticker.C:}
   n.mu.Lock();id,home:=n.info.FrameTicket,n.info.HomeDERP;n.mu.Unlock()
   if id==0{continue}
   n.ReportFrame(id+1,1,100000,1920,1080,2)
   n.ReportFrame(id,map[string]int{"a":800,"b":250,"c":550,"d":210,"e":180}[home],100000,1920,1080,2)
  }
 }()
 picked:=0
 apply:=func(id int)bool{
  n.mu.Lock();defer n.mu.Unlock()
  picked=id
  n.info.HomeDERP=map[int]string{0:"c",1:"a",2:"b",4:"d",5:"e"}[id]
  return true
 }
 if n.compareFrames(ctx,ch,rows,"c",0,apply)!="compared"||picked!=5||rows[0].FrameMS!=800||rows[1].FrameMS!=250{t.Fatal(picked,rows)}
 t.Log("full-frame winner e (fourth candidate), local HTTPS winner a")
}
func TestRelayPartialScan(t *testing.T){
 rows:=[]RelayLine{{ID:1,endpoints:[]relayEndpoint{{host:"dead"},{host:"alternate"}}},{ID:2,endpoints:[]relayEndpoint{{host:"slow"}}}}
 ctx,cancel:=context.WithTimeout(context.Background(),200*time.Millisecond);defer cancel()
 progress:=0
 scanLines(ctx,rows,func(ctx context.Context,ep relayEndpoint)int{
  switch ep.host{case "dead":return -1;case "alternate":return 20}
  <-ctx.Done();return -1
 },func(){progress++})
 if rows[0].MS!=20||progress<2{t.Fatal(rows,progress)}
}

func TestRelayOfficialMap(t *testing.T){
 if os.Getenv("PIGDESK_LAB")!="1"{t.Skip()}
 c:=http.Client{Timeout:6*time.Second}
 res,err:=c.Get("https://login.tailscale.com/derpmap/default")
 if err!=nil{t.Skip("official map unavailable")}
 defer res.Body.Close()
 if res.StatusCode!=200{t.Skip("map unavailable")}
 var dm tailcfg.DERPMap
 if err:=json.NewDecoder(io.LimitReader(res.Body,2<<20)).Decode(&dm);err!=nil{t.Fatal(err)}
 rows:=relayLines(&dm)
 if len(rows)==0{t.Fatal("no public regions")}
 ctx,stop:=context.WithTimeout(context.Background(),6500*time.Millisecond);defer stop()
 start:=time.Now()
 first:=time.Duration(0)
 scanLines(ctx,rows,measureEndpoint,func(){
  if first==0{for _,l:=range rows{if l.MS>0{first=time.Since(start);break}}}
 })
 for _,l:=range rows{t.Logf("regional %s %s nodes=%d ms=%d",l.Code,l.Name,l.Nodes,l.MS)}
 good,total:=0,0
 for _,l:=range rows{if l.MS>0{good++};total+=l.Nodes}
 t.Logf("official map regions=%d endpoints=%d reached=%d first=%v scan=%v",len(rows),total,good,first,time.Since(start))
}

func TestRelayHistoryRotation(t *testing.T){
 now:=time.Now()
 h:=routeHistory{}
 h.record([]RelayLine{{Code:"a",FrameMS:400},{Code:"b",FrameMS:250,Jitter:90},{Code:"c",FrameMS:275,Jitter:10},{Code:"d",tried:true}},now)
 rows:=[]RelayLine{{Code:"a"},{Code:"d"},{Code:"b"},{Code:"c"},{Code:"e"},{Code:"f"},{Code:"home"}}
 h.order(rows,"home",now)
 for i,want:=range []string{"c","e","b","f","a","d","home"}{if rows[i].Code!=want||rows[i].FrameMS!=0{t.Fatal(rows)}}
 h.order(rows,"home",now.Add(16*time.Minute))
 if len(h)!=0{t.Fatal("old route retained")}
}

func TestRelayRegional(t *testing.T){
 dm:=&tailcfg.DERPMap{Regions:map[int]*tailcfg.DERPRegion{}}
 for i,code:=range []string{"hkg","tpe","cn-szx","other","tpe-test"}{
  id:=900+i
  dm.Regions[id]=&tailcfg.DERPRegion{RegionID:id,RegionCode:code,Nodes:[]*tailcfg.DERPNode{{RegionID:id,HostName:"managed.example.invalid",STUNOnly:i==4}}}
 }
 rows:=relayLines(dm)
 if len(rows)!=4{t.Fatal(rows)}
 scanLines(context.Background(),rows,func(context.Context,relayEndpoint)int{t.Fatal("unexpected probe");return 0},func(){})
 rows=append([]RelayLine{{Code:"tok",MS:5},{Code:"sin",MS:20},{Code:"lon",MS:40}},rows...)
 prioritizeRegional(rows,"tok")
 if rows[1].Code!="sin"||rows[2].Code!="hkg"||rows[3].Code!="tpe"||rows[4].Code!="cn-szx"||!allowedPair(dm,903){t.Fatal(rows)}
 if measuredCost(400,400,100,360)<=measuredCost(405,405,150,150){t.Fatal("unstable first reply won")}
}

func TestRelayLondonDetour(t *testing.T){
 rows:=[]RelayLine{{Code:"lhr",MS:120},{Code:"fra",MS:125},{Code:"nyc",MS:130},{Code:"hkg",MS:210}}
 prioritizeForPath(rows,"lhr",true)
 if rows[0].Code!="hkg"{t.Fatal(rows)}
 dm:=&tailcfg.DERPMap{Regions:map[int]*tailcfg.DERPRegion{20:{RegionID:20,RegionCode:"hkg",Nodes:[]*tailcfg.DERPNode{{HostName:"derp20a.tailscale.com"}}}}}
 if !allowedPair(dm,20)||allowedPair(dm,9)||allowedPair(nil,20){t.Fatal("map validation")}
 dm.Regions[20].Avoid=true
 if allowedPair(dm,20){t.Fatal("avoided region")}
 ch:=make(chan int,1)
 offerPair(ch,20);offerPair(ch,0);offerPair(ch,1000)
 if <-ch!=0{t.Fatal("stale preference")}
}

func TestRelayAsymmetricHome(t *testing.T){
 rows:=[]RelayLine{{ID:2,Code:"fra"},{ID:20,Code:"hkg"}}
 ch:=make(chan int,1)
 n:=Node{lineCmd:ch,info:Info{HomeDERP:"hkg",ProbeRegion:"lhr",Route:"Relay"}}
 ctx,cancel:=context.WithTimeout(context.Background(),6*time.Second)
 defer cancel()
 go func(){
  tick:=time.NewTicker(5*time.Millisecond)
  defer tick.Stop()
  for{
   select{case <-ctx.Done():return;case <-tick.C:}
   n.mu.Lock()
   id,pair:=n.info.FrameTicket,n.info.PairRegion
   n.mu.Unlock()
   if id==0{continue}
   ms:=900
   if pair==20{ms=280}
   n.ReportTimedFrame(id,ms,100000,1920,1080,2,ms-50)
  }
 }()
 apply:=func(id int)bool{
  n.mu.Lock();defer n.mu.Unlock()
  n.info.PairRegion=id
  return true
 }
 result:=n.compareRoutes(ctx,ch,rows,"hkg",0,apply,1)
 n.mu.Lock()
 defer n.mu.Unlock()
 if result!="compared"||n.info.PairRegion!=20||rows[0].FrameMS!=280{t.Fatal("missed paired home",result,rows)}
}

func TestRelayPacificCandidates(t *testing.T){
 rows:=[]RelayLine{{Code:"lhr",MS:12},{Code:"par",MS:20},{Code:"mad",MS:25},{Code:"fra",MS:30},{Code:"sea",MS:120},{Code:"lax",MS:140},{Code:"sin",MS:145},{Code:"tok",MS:167},{Code:"hkg",MS:185}}
 prioritizeForPath(rows,"lhr",true)
 if rows[0].Code!="hkg"||rows[1].Code!="sin"||rows[2].Code!="sea"||rows[3].Code!="lhr"{t.Fatal(rows)}
 dm:=&tailcfg.DERPMap{Regions:map[int]*tailcfg.DERPRegion{}}
 for i,code:=range []string{"tok","sin","lax","sea","lhr","sfo"}{
  id:=i+1
  dm.Regions[id]=&tailcfg.DERPRegion{RegionID:id,RegionCode:code,Nodes:[]*tailcfg.DERPNode{{RegionID:id,HostName:"derp7e.tailscale.com"}}}
  if !allowedPair(dm,id){t.Fatal(code)}
  dm.Regions[id].Nodes[0].HostName="untrusted.invalid"
  if allowedPair(dm,id){t.Fatal("unlisted endpoint")}
 }
}

func TestRelayFastCrossing(t *testing.T){
 if frameWins(65,45)||!fastCrossing(65,45)||fastCrossing(65,51)||fastCrossing(52,49)||fastCrossing(48,34)||fastCrossing(65,0){t.Fatal("fast margin")}
 rows:=[]RelayLine{{Code:"sfo",MS:3},{Code:"hkg",MS:135},{Code:"tok",MS:110},{Code:"sea",MS:21}}
 prioritizeForPath(rows,"lhr",true)
 if rows[2].Code!="sfo"{t.Fatal(rows)}
}
func TestRelayConfirmFastCrossing(t *testing.T){
 for _,last:=range []int{46,55}{
  rows:=[]RelayLine{{ID:2,Code:"sfo"},{ID:20,Code:"hkg"}}
  ch:=make(chan int,1)
  n:=Node{lineCmd:ch,info:Info{HomeDERP:"hkg",Route:"Relay"}}
  ctx,cancel:=context.WithTimeout(context.Background(),6*time.Second)
  go func(){
   tick:=time.NewTicker(5*time.Millisecond)
   defer tick.Stop()
   samples:=[]int{65,65,45,44,45,last}
   for _,ms:=range samples{
    for{
     select{case <-ctx.Done():return;case <-tick.C:}
     n.mu.Lock();id:=n.info.FrameTicket;n.mu.Unlock()
     if id==0{continue}
     n.ReportTimedFrame(id,ms,100000,1920,1080,2,ms-12)
     break
    }
   }
  }()
  current:=0
  apply:=func(id int)bool{
   current=id
   n.mu.Lock();defer n.mu.Unlock()
   if id==2{n.info.HomeDERP="sfo"}else{n.info.HomeDERP="hkg"}
   return true
  }
  n.compareRoutes(ctx,ch,rows,"hkg",0,apply,1)
  cancel()
  if (current==2)!=(last<=50)||rows[0].Samples!=4||rows[0].FrameMS!=last||rows[0].Jitter!=last-44{t.Fatal(last,current,rows)}
 }
}

func TestRelaySimultaneousDiscovery160(t *testing.T){
 relay:=&ipnstate.PingResult{DERPRegionID:20,LatencySeconds:.08}
 direct:=&ipnstate.PingResult{Endpoint:"endpoint",LatencySeconds:.02}
 now:=time.Unix(1234,0)
 var s directSearch
 for i,want:=range []time.Duration{300*time.Millisecond,650*time.Millisecond,1500*time.Millisecond,4*time.Second,20*time.Second}{
  d,renew:=s.step(now,relay,nil,pathInterval(false,i))
  if d!=want||renew!=(i==1){t.Fatal(i,d,renew)}
  now=now.Add(d)
 }
 if d,b:=s.step(now,direct,nil,15*time.Second);d!=15*time.Second||b||s.replies!=0{t.Fatal("direct sleep")}
 for i:=0;i<3;i++{
  if _,b:=s.step(now,relay,nil,time.Second);b!=(i==0)||s.fallBack!=(i==0){t.Fatal("direct-loss refresh",i)}
 }
 if d,b:=s.step(now,nil,context.DeadlineExceeded,8*time.Second);d!=8*time.Second||b{t.Fatal("failed probe")}
 t.Log("first four path retries after relay replies: 300ms,650ms,1500ms,4s")
}

func TestRelayHandoff161(t *testing.T){
 n:=new(Node)
 now:=time.Unix(123,0)
 if !n.reserveDiscovery(now,false)||!n.reserveDiscovery(now.Add(time.Second),true){t.Fatal("stale address retained")}
 if n.reserveDiscovery(now.Add(4*time.Second),true)||n.reserveDiscovery(now.Add(6*time.Second),false){t.Fatal("refresh storm")}
 if !n.reserveDiscovery(now.Add(6*time.Second),true){t.Fatal("second handoff")}
 g:=linkGuard{enabled:true,relay:true,level:1}
 var w frameWindow
 if inputSlot(g,&w,time.Second)!=4*time.Millisecond||inputSlot(g,&w,200*time.Millisecond)!=8*time.Millisecond{t.Fatal("click")}
 w.congested=true
 if inputSlot(g,&w,time.Second)!=time.Second/60{t.Fatal("congestion bypass")}
}

func TestRelayPeerRelay162(t *testing.T){
 n:=Node{info:Info{Route:"Relay",HomeDERP:"hkg",PreferredLine:20,PairRegion:20,Comparing:true},lineCmd:make(chan int,1),pathWake:make(chan struct{},1)}
 ctx,cancel:=context.WithCancel(context.Background())
 defer cancel()
 n.cancelCompare=cancel
 if !n.setPeerRouteLocked("hkg",true)||!n.info.PeerRelayed||ctx.Err()==nil||len(n.pathWake)!=1{t.Fatal("active peer relay not preferred")}
 if n.Line(-3)||n.Line(7){t.Fatal("DERP pin accepted on peer relay")}
 if frameRoute(n.info,"hkg",false){t.Fatal("DERP trial allowed on peer relay")}
 if !n.Line(-4){t.Fatal("automatic DERP pin not released")}
 if <-n.lineCmd!= -4{t.Fatal("wrong reset command")}
 n.info.ManualLine=7
 if n.setPeerRouteLocked("hkg",true){t.Fatal("discarded configured manual fallback")}
 n.info.ManualLine=0
 if n.setPeerRouteLocked("tok",false)||n.info.PeerRelayed||n.info.PeerHomeDERP!="tok"{t.Fatal("peer relay fallback")}
 if frameRoute(n.info,"hkg",true)||!frameRoute(n.info,"hkg",false){t.Fatal("mixed paired route credited")}
 n.info.PeerHomeDERP="hkg"
 if !frameRoute(n.info,"hkg",true){t.Fatal("both homes match")}

 var d directSearch
 now:=time.Unix(1234,0)
 direct:=&ipnstate.PingResult{Endpoint:"endpoint",LatencySeconds:.012}
 peer:=&ipnstate.PingResult{PeerRelay:"endpoint",LatencySeconds:.018}
 if _,b:=d.step(now,direct,nil,time.Second);b{t.Fatal("healthy direct refreshed")}
 if _,b:=d.step(now,nil,context.DeadlineExceeded,time.Second);b||d.fallBack{t.Fatal("timeout claimed direct loss")}
 if wait,b:=d.step(now.Add(time.Second),peer,nil,time.Second);wait!=300*time.Millisecond||!b||!d.fallBack{t.Fatal("direct loss not renewed")}
 if _,b:=d.step(now.Add(2*time.Second),peer,nil,time.Second);b||d.fallBack{t.Fatal("duplicate refresh")}
 t.Log("existing UDP peer-relay path suppresses DERP comparisons, still retries direct")
}

func TestRelayManagedRoutes162(t *testing.T){
 dm:=&tailcfg.DERPMap{Regions:map[int]*tailcfg.DERPRegion{
  20:{RegionID:20,RegionCode:"hkg",Nodes:[]*tailcfg.DERPNode{{HostName:"derp20a.tailscale.com"}}},
  900:{RegionID:900,RegionCode:"cmcc-gd",Nodes:[]*tailcfg.DERPNode{{RegionID:900,HostName:"managed1.example.invalid"}}},
  901:{RegionID:901,RegionCode:"telecom-gd",Nodes:[]*tailcfg.DERPNode{{RegionID:901,HostName:"managed2.example.invalid"}}},
  902:{RegionID:902,RegionCode:"cn-unsafe",Nodes:[]*tailcfg.DERPNode{{RegionID:902,HostName:"managed3.example.invalid",InsecureForTests:true}}},
  903:{RegionID:903,RegionCode:"cn-avoid",Avoid:true,Nodes:[]*tailcfg.DERPNode{{RegionID:903,HostName:"managed4.example.invalid"}}},
  904:{RegionID:904,RegionCode:"cn-stun",Nodes:[]*tailcfg.DERPNode{{RegionID:904,HostName:"managed5.example.invalid",STUNOnly:true}}},
  905:{RegionID:905,RegionCode:"cn-wrong",Nodes:[]*tailcfg.DERPNode{{RegionID:906,HostName:"managed6.example.invalid"}}},
  99:{RegionID:99,RegionCode:"cn-other",Nodes:[]*tailcfg.DERPNode{{RegionID:99,HostName:"unmanaged.example.invalid"}}},
 }}
 rows:=relayLines(dm)
 if len(rows)!=3||!allowedPair(dm,900)||!allowedPair(dm,901)||allowedPair(dm,902)||allowedPair(dm,903)||allowedPair(dm,904)||allowedPair(dm,905)||allowedPair(dm,99){t.Fatal(rows)}
 scanLines(context.Background(),rows,func(_ context.Context,ep relayEndpoint)int{
  if ep.host!="derp20a.tailscale.com"{t.Error("custom endpoint dialed",ep.host);return -1}
  return 12
 },func(){})
 rankLines(rows)
 prioritizeForPath(rows,"hkg",true)
 if rows[0].ID!=900||rows[1].ID!=901||rows[2].ID!=20||rows[0].MS!=0{t.Fatal("authorized regions not tried",rows)}
 t.Log("managed multi-carrier regions enter paired full-frame trials without arbitrary HTTPS probing")
}

// Synthetic clock only: a moderate authenticated DERP path used to
// stop requesting NAT discovery after the first two successful replies,
// even when its RTT alone exceeds the interactive target. Keep the
// original initial burst and add quiet 2/4/5 minute retry opportunities.
func TestRelayPeriodicDirectSearch163(t *testing.T){
 base:=time.Unix(1234,0)
 p:=&ipnstate.PingResult{DERPRegionID:20,LatencySeconds:.085}
 var d directSearch
 n:=new(Node)
 if wait,renew:=d.step(base,p,nil,time.Second);wait!=300*time.Millisecond||renew{t.Fatal("first reply",wait,renew)}
 at:=base.Add(300*time.Millisecond)
 if wait,renew:=d.step(at,p,nil,time.Second);wait!=650*time.Millisecond||!renew||!n.reserveDiscovery(at,false){t.Fatal("initial discovery",wait,renew)}
 if !d.retrial.Equal(at.Add(2*time.Minute)){t.Fatal("initial retry schedule",d.retrial)}
 for i:=0;i<3;i++{if _,renew:=d.step(at.Add(time.Duration(i+1)*time.Second),p,nil,20*time.Second);renew{t.Fatal("duplicate initial refresh")}}
 firstDue:=at.Add(2*time.Minute)
 if _,renew:=d.step(firstDue.Add(-time.Nanosecond),p,nil,20*time.Second);renew{t.Fatal("premature periodic refresh")}
 for i,next:=range []time.Duration{4*time.Minute,5*time.Minute,5*time.Minute}{
  when:=d.retrial
  wait,renew:=d.step(when,p,nil,20*time.Second)
  if wait!=300*time.Millisecond||!renew||d.fallBack||d.retrialBackoff!=next||!d.retrial.Equal(when.Add(next)){t.Fatal("periodic burst",i,wait,renew,d)}
  if !n.reserveDiscovery(when,false)||n.reserveDiscovery(when.Add(time.Second),false){t.Fatal("shared cooldown",i)}
  for j:=0;j<4;j++{if _,renew:=d.step(when.Add(time.Duration(j+1)*time.Second),p,nil,20*time.Second);renew{t.Fatal("burst repeated refresh",i,j)}}
 }
 t.Log("synthetic DERP discovery: initial burst then bounded 2/4/5 minute retrials, shared cooldown, no route pin")
}

// Do not broaden periodic probing to a healthy DERP, the authenticated
// UDP relay path or failed/very slow ping (existing pathHealth handles
// failures). One costly sample after an error does not establish that a
// retry is needed. Direct recovery resets the periodic retry schedule.
func TestRelayPeriodicDirectSearchBoundaries163(t *testing.T){
 at:=time.Unix(1234,0)
 for _,p:=range []*ipnstate.PingResult{
  {DERPRegionID:20,LatencySeconds:.05},
  {DERPRegionID:20,LatencySeconds:.35},
  {DERPRegionID:20,PeerRelay:"peer",LatencySeconds:.18},
  {PeerRelay:"peer",LatencySeconds:.18},
 }{
  var d directSearch
  for i:=0;i<5;i++{if _,renew:=d.step(at.Add(time.Duration(i)*time.Second),p,nil,time.Second);renew!=(i==1){t.Fatal("initial burst changed",p,i)}}
  if _,renew:=d.step(at.Add(time.Hour),p,nil,20*time.Second);renew||!d.retrial.IsZero(){t.Fatal("ineligible periodic refresh",p,d)}
 }
 p:=&ipnstate.PingResult{DERPRegionID:20,LatencySeconds:.08}
 var d directSearch
 d.step(at,p,nil,time.Second);d.step(at.Add(time.Second),p,nil,time.Second)
 due:=d.retrial
 for i:=0;i<3;i++{d.step(at.Add(time.Duration(i+2)*time.Second),p,nil,time.Second)}
 if _,renew:=d.step(due,nil,context.DeadlineExceeded,20*time.Second);renew{t.Fatal("missing reply claimed elapsed retry")}
 if _,renew:=d.step(due.Add(time.Second),p,nil,20*time.Second);renew{t.Fatal("only one costly reply after failure")}
 healthy:=&ipnstate.PingResult{DERPRegionID:20,LatencySeconds:.04}
 if _,renew:=d.step(due.Add(2*time.Second),healthy,nil,20*time.Second);renew{t.Fatal("healthy path retried")}
 if _,renew:=d.step(due.Add(3*time.Second),p,nil,20*time.Second);renew{t.Fatal("only one costly reply after recovery")}
 if _,renew:=d.step(due.Add(4*time.Second),p,nil,20*time.Second);!renew{t.Fatal("consecutive costly replies did not renew")}
 direct:=&ipnstate.PingResult{Endpoint:"endpoint",LatencySeconds:.01}
 if _,renew:=d.step(due.Add(5*time.Second),direct,nil,15*time.Second);renew||!d.retrial.IsZero()||d.retrialBackoff!=0{t.Fatal("direct recovery should reset retry schedule")}
 if wait,renew:=d.step(due.Add(6*time.Second),p,nil,20*time.Second);!renew||!d.fallBack||wait!=300*time.Millisecond{t.Fatal("direct loss burst changed",renew,wait)}
}
