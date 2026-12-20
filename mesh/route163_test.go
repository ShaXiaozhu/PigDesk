package mesh

import (
 "context"
 "testing"
 "time"
)

// A low input path and a low video-return path can live on different
// carriers. Compare both ways of using one region and keep the measured
// winner, without mistaking the paired home for the independent path.
func TestRelayIndependentReturn163(t *testing.T){
 rows:=[]RelayLine{{ID:7,Code:"tok"},{ID:20,Code:"hkg"}}
 ch:=make(chan int,1)
 n:=Node{lineCmd:ch,info:Info{HomeDERP:"tok",PeerHomeDERP:"tok",Route:"Relay"}}
 ctx,cancel:=context.WithTimeout(context.Background(),9*time.Second)
 defer cancel()
 current:=homeChoice{}
 attempts:=[]homeChoice{}
 apply:=func(c homeChoice)bool{
  current=c
  attempts=append(attempts,c)
  n.mu.Lock();defer n.mu.Unlock()
  n.info.HomeDERP="tok";n.info.PeerHomeDERP="tok";n.info.PairRegion=0
  if c.id==20{
   n.info.HomeDERP="hkg"
   if c.paired{n.info.PairRegion=20;n.info.PeerHomeDERP="hkg"}
  }
  return true
 }
 stopped:=make(chan struct{})
 go func(){
  defer close(stopped)
  tick:=time.NewTicker(time.Millisecond);defer tick.Stop()
  for{
   select{case <-ctx.Done():return;case <-tick.C:}
   n.mu.Lock();ticket,home,remote:=n.info.FrameTicket,n.info.HomeDERP,n.info.PeerHomeDERP;n.mu.Unlock()
   if ticket==0{continue}
   ms:=300
   if home=="hkg"{
    if remote=="tok"{ms=75}else{ms=150}
   }
   n.ReportTimedFrame(ticket,ms,100000,1920,1080,2,ms-20)
  }
 }()
 result:=n.comparePathModes(ctx,ch,rows,"tok",homeChoice{},apply,1,true)
 cancel();<-stopped
 if result!="compared"||current!=(homeChoice{20,false})||len(attempts)!=3||attempts[0]!=(homeChoice{20,false})||attempts[1]!=(homeChoice{20,true})||rows[1].FrameMS!=75{
  t.Fatal(result,current,attempts,rows)
 }
 t.Log("synthetic route choice: independent controller Hong Kong + peer Tokyo beat shared Hong Kong")
}

func TestRelayRejectMixedPath163(t *testing.T){
 info:=Info{Route:"Relay",HomeDERP:"hkg",PeerHomeDERP:"tok"}
 c:=homeChoice{20,false}
 if !candidateRoute(info,"hkg",c,true)||candidateRoute(info,"hkg",homeChoice{20,true},true){t.Fatal("independent path")}
 paired:=info;paired.PairRegion=20
 if candidateRoute(paired,"hkg",homeChoice{20,true},true){t.Fatal("remote still on previous home")}
 paired.PeerHomeDERP="hkg"
 if !candidateRoute(paired,"hkg",homeChoice{20,true},true)||candidateRoute(paired,"hkg",c,true)||sameFramePath(info,paired){t.Fatal("paired path")}
 unknown:=info;unknown.PeerHomeDERP=""
 if candidateRoute(unknown,"hkg",c,true){t.Fatal("remote route not known")}
 ch:=make(chan int,1)
 n:=Node{lineCmd:ch,info:info}
 ctx,cancel:=context.WithTimeout(context.Background(),time.Second);defer cancel()
 result:=make(chan bool,1)
 go func(){_,ok:=n.frameSample(ctx,ch,"hkg",false);result<-ok}()
 // A real-frame ticket is created under the route lock; deliberately
 // switch the remote path before the same ticket's completion arrives.
 for ctx.Err()==nil{
  n.mu.Lock();ticket:=n.info.FrameTicket
  if ticket!=0{n.info.PeerHomeDERP="fra"}
  n.mu.Unlock()
  if ticket!=0{n.ReportTimedFrame(ticket,40,100000,1920,1080,2,15);break}
  time.Sleep(time.Millisecond)
 }
 select{case ok:=<-result:if ok||ctx.Err()!=nil{t.Fatal("credited a mixed path")};case <-ctx.Done():t.Fatal("route ticket timeout")}
}

func TestRelayDirectRelease163(t *testing.T){
 n:=Node{info:Info{Route:"Relay",PreferredLine:20,PairRegion:20},pathWake:make(chan struct{},1),lineCmd:make(chan int,1)}
 n.setRouteLocked("Direct")
 if !n.releaseDirectPreferenceLocked()||len(n.pathWake)!=1{t.Fatal("direct recovery retained automatic pin")}
 if !n.Line(-4)||<-n.lineCmd!= -4||!n.Line(-4)||len(n.lineCmd)!=0{t.Fatal("automatic reset not coalesced")}
 n.info.ManualLine=20
 if n.releaseDirectPreferenceLocked(){t.Fatal("manual fallback discarded")}
 n.info.ManualLine=0;n.info.PairRegion=0;n.info.PreferredLine=20
 if !n.releaseDirectPreferenceLocked(){t.Fatal("independent pin retained")}
 n.info.PreferredLine=0
 if n.releaseDirectPreferenceLocked(){t.Fatal("unnecessary reset")}
}

func TestRelayTargetRoute163(t *testing.T){
 // The first-strip weighting used to prune 49 ms full refreshes when
 // the current 55 ms route delivered only a small leading strip quickly.
 // These are route diagnostics only, not physical-display measurements.
 near:=frameReply{ms:49,size:100000,w:1920,h:1080,q:2,first:48}
 if pruneFrame(near,56,55)||!pruneFrame(near,56,49){t.Fatal("premature target probe cutoff")}
 if !betterMeasuredRoute(55,55,56,49,65)||betterMeasuredRoute(100,49,65,52,53)||
  betterMeasuredRoute(52,52,53,49,65)||betterMeasuredRoute(55,55,56,0,0){t.Fatal("target hysteresis or dominance")}
 if betterLineRecord(RelayLine{FrameMS:49,Cost:65},52,53)||!betterLineRecord(RelayLine{FrameMS:52,Cost:53},49,65){t.Fatal("losing mode overwrote confirmed target record")}
 history:=routeHistory{};now:=time.Unix(1,0)
 history.record([]RelayLine{{Code:"lead",FrameMS:52,Cost:53},{Code:"whole",FrameMS:49,Cost:65}},now)
 ordered:=[]RelayLine{{Code:"lead"},{Code:"whole"}}
 history.order(ordered,"base",now)
 if ordered[0].Code!="whole"{t.Fatal("confirmed target not prioritized on next scan",ordered)}

 rows:=[]RelayLine{{ID:1,Code:"base"},{ID:2,Code:"whole"},{ID:3,Code:"lead"}}
 ch:=make(chan int,1)
 n:=Node{lineCmd:ch,info:Info{HomeDERP:"base",Route:"Relay"}}
 ctx,stop:=context.WithTimeout(context.Background(),10*time.Second)
 defer stop()
 done:=make(chan struct{})
 go func(){
  defer close(done)
  tick:=time.NewTicker(time.Millisecond);defer tick.Stop()
  for{
   select{case <-ctx.Done():return;case <-tick.C:}
   n.mu.Lock();ticket,home:=n.info.FrameTicket,n.info.HomeDERP;n.mu.Unlock()
   if ticket==0{continue}
   ms,first:=55,3
   if home=="whole"{ms,first=49,48}
   if home=="lead"{ms,first=52,1}
   n.ReportTimedFrame(ticket,ms,100000,1920,1080,2,first)
  }
 }()
 selected:=0
 apply:=func(id int)bool{
  selected=id
  n.mu.Lock();defer n.mu.Unlock()
  n.info.HomeDERP=map[int]string{0:"base",2:"whole",3:"lead"}[id]
  return true
 }
 result:=n.compareRoutes(ctx,ch,rows,"base",0,apply,2)
 stop();<-done
 if result!="compared"||selected!=2||rows[1].Samples!=4||rows[1].FrameMS!=49||rows[2].FrameMS!=52{
  t.Fatal("did not prefer confirmed full-frame route",result,selected,rows)
 }
 t.Log("synthetic route choice: confirmed 49 ms full-frame route, despite faster first-strip alternatives")
}
