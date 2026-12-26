package mesh

import(
 "context"
 "testing"
 "time"
)

func TestRelaySecondHint172(t *testing.T){
 rows:=surveyFixture171()
 h:=map[int]int{1:11,2:130,3:15,4:8}
 plan:=twoEndPlan(rows,h,"tor","tor",false,90,75)
 if plan!=[2]int{2,3}{t.Fatal(plan)}
 rows[1].managed=true
 ids:=promoteTwoEnds(rows,plan)
 if ids!=[2]int{3,4}||rows[0].ID!=3||rows[1].ID!=4{t.Fatal(ids,rows)}
 // An explicitly managed front entry must keep its turn.
 rows=surveyFixture171()
 rows[0].managed=true
 promoteTwoEnds(rows,twoEndPlan(rows,h,"tor","tor",false,90,75))
 if rows[0].ID!=3||rows[1].ID!=1||rows[2].ID!=4{t.Fatal(rows)}
 for _,tc:=range []struct{first int;h map[int]int;want [2]int}{
  {75,map[int]int{2:53,3:15,4:38},[2]int{2,3}},
  {75,map[int]int{2:53,3:15,4:39},[2]int{2,-1}},
  {75,map[int]int{3:15},[2]int{-1,-1}},
  {65,h,[2]int{-1,-1}},
 }{
  if got:=twoEndPlan(surveyFixture171(),tc.h,"tor","tor",false,90,tc.first);got!=tc.want{t.Fatal(tc,got)}
 }
}

// Same synthetic submissions and local ranking, including an optimistic
// first suggestion which misses the target. Omit the second host leg in
// the control run. Never assume that a low HTTPS time is a fast frame.
func TestRelayDualFallback172(t *testing.T){
 run:=func(second,unstable bool)(int,int){
  t.Helper()
  rows:=[]RelayLine{
   {ID:1,Code:"hkg",MS:142},{ID:2,Code:"sea",MS:9},
   {ID:3,Code:"nyc",MS:15},{ID:4,Code:"lax",MS:25},
  }
  for i:=range rows{rows[i].endpoints=[]relayEndpoint{{host:"derp1.tailscale.com"}}}
  codes:=[]string{"hkg","hkg","sea","nyc","lax"}
  ch:=make(chan int,1)
  n:=Node{lineCmd:ch,info:Info{Route:"Relay",HomeDERP:"hkg",PeerHomeDERP:"hkg"}}
  n.startSurveyLocked(ch)
  hints:=[]RelayLine{{ID:1,MS:174},{ID:2,MS:39},{ID:3,MS:300}}
  if second{hints=append(hints,RelayLine{ID:4,MS:37})}
  n.ReportSurvey(encodeSurvey(n.info.RouteSurvey,hints))
  ctx,stop:=context.WithTimeout(context.Background(),6*time.Second)
  defer stop()
  var attempts []homeChoice
  apply:=func(c homeChoice)bool{
   attempts=append(attempts,c)
   n.mu.Lock();defer n.mu.Unlock()
   n.info.HomeDERP,n.info.PeerHomeDERP,n.info.PairRegion=codes[c.id],"hkg",0
   if c.paired{n.info.PeerHomeDERP,n.info.PairRegion=codes[c.id],c.id}
   return true
  }
  done:=make(chan int,1)
  go func(){
   tick:=time.NewTicker(time.Millisecond);defer tick.Stop()
   count,confirmed:=0,0
   for{
    select{case <-ctx.Done():done<-count;return;case <-tick.C:}
    n.mu.Lock()
    id,pair,code:=n.info.FrameTicket,n.info.PairRegion,n.info.HomeDERP
    n.mu.Unlock()
    if id==0{continue}
    count++
    ms,first:=380,316
    switch{
    case pair==0&&code=="hkg":ms,first=351,316
    case pair==2:ms,first=59,50
    case pair==4:
     confirmed++
     ms,first=46,35
     if unstable&&confirmed==4{ms,first=180,157}
    }
    n.ReportTimedFrame(id,ms,32028,1920,1080,2,first)
   }
  }()
  result:=n.comparePathOutcome(ctx,ch,rows,"hkg",homeChoice{},apply,3,true,routeTrialPolicy{automatic:true,settleTick:time.Millisecond})
  err:=ctx.Err()
  stop()
  count:=<-done
  want:=4
  if unstable{want=2}
  if err!=nil||result.target==unstable||len(attempts)<2||
     attempts[0]!=(homeChoice{2,true})||second&&attempts[1]!=(homeChoice{4,true})||
     attempts[len(attempts)-1]!=(homeChoice{want,true}){t.Fatal(err,second,unstable,result,attempts,rows)}
  for _,r:=range rows{if r.ID==want&&r.measuredPair&&(unstable||r.Samples==4){return len(attempts),count}}
  t.Fatal("unconfirmed result",rows)
  return 0,0
 }
 before,old:=run(false,false)
 after,next:=run(true,false)
 fallback,_:=run(true,true)
 if before<=after||old<=next||after!=2||next!=8||fallback<=2{t.Fatal(before,old,after,next,fallback)}
 t.Logf("fallback172 synthetic 1080p: trial switches %d -> %d, complete frame requests %d -> %d, rejected slow fourth sample",before,after,old,next)
}
