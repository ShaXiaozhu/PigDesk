package mesh

import (
 "context"
 "testing"
 "time"
)

func surveyFixture171()[]RelayLine{
 rows:=[]RelayLine{{ID:1,Code:"tor",MS:200},{ID:2,Code:"hkg",MS:8},{ID:3,Code:"tok",MS:15},{ID:4,Code:"sin",MS:22}}
 for i:=range rows{rows[i].endpoints=[]relayEndpoint{{host:"derp1.tailscale.com"}}}
 return rows
}

// Run the actual automatic comparison and ticket handling. Identical
// 1080p submissions on each path. Only availability of the far-end
// response differs. A bad fourth frame must undo an optimistic hint.
func TestRelayTwoEndTrial171(t *testing.T){
 run:=func(hints,slow bool,peer string)(int,int){
  t.Helper()
  rows:=surveyFixture171()
  codes:=[]string{"tor","tor","hkg","tok","sin"}
  ch:=make(chan int,1)
  n:=Node{lineCmd:ch,info:Info{Route:"Relay",HomeDERP:"tor",PeerHomeDERP:peer}}
  n.startSurveyLocked(ch)
  if hints{
   data:=encodeSurvey(n.info.RouteSurvey,[]RelayLine{{ID:2,MS:360},{ID:3,MS:200},{ID:4,MS:12}})
   n.ReportSurvey(data)
  }
  ctx,cancel:=context.WithTimeout(context.Background(),6*time.Second)
  defer cancel()
  var attempts []homeChoice
  apply:=func(c homeChoice)bool{
   attempts=append(attempts,c)
   n.mu.Lock();defer n.mu.Unlock()
   n.info.HomeDERP,n.info.PeerHomeDERP,n.info.PairRegion=codes[c.id],peer,0
   if c.paired{n.info.PeerHomeDERP,n.info.PairRegion=codes[c.id],c.id}
   return true
  }
  done:=make(chan int,1)
  go func(){
   tick:=time.NewTicker(time.Millisecond);defer tick.Stop()
   total,confirmed:=0,0
   for{
    select{case <-ctx.Done():done<-total;return;case <-tick.C:}
    n.mu.Lock()
    id,code,pair:=n.info.FrameTicket,n.info.HomeDERP,n.info.PairRegion
    n.mu.Unlock()
    if id==0{continue}
    total++
    ms,first:=680,630
    switch{
    case code=="tor"&&pair==0:ms,first=600,530
    case pair==4:
     confirmed++
     ms,first=46,34
     if slow&&confirmed==4{ms,first=165,140}
    case slow&&pair==2:ms,first=49,37
    }
    n.ReportTimedFrame(id,ms,32028,1920,1080,2,first)
   }
  }()
  policy:=routeTrialPolicy{automatic:true,settleTick:time.Millisecond}
  result:=n.comparePathOutcome(ctx,ch,rows,"tor",homeChoice{},apply,len(rows),true,policy)
  err:=ctx.Err()
  cancel()
  count:=<-done
  winner:=4
  if slow{winner=2}
  if err!=nil||!result.target||len(attempts)==0||attempts[len(attempts)-1]!=(homeChoice{winner,true})||
     hints&&attempts[0]!=(homeChoice{4,true})||n.info.RouteSurvey!=0{t.Fatal(err,result,attempts,rows)}
  for _,l:=range rows{if l.ID==winner&&l.Samples==4&&l.FrameMS<=50{return len(attempts),count}}
  t.Fatal("expected four fresh frames",rows)
  return 0,0
 }
 switches,requests:=run(false,false,"tor")
 next,fewer:=run(true,false,"tor")
 alt,recheck:=run(true,true,"tor")
 match,peerFrames:=run(true,false,"sin")
 if next!=1||fewer!=6||switches<=next||requests<=fewer||alt<=1||recheck<10||match!=1||peerFrames!=6{
  t.Fatal(switches,requests,next,fewer,alt,recheck,match,peerFrames)
 }
 t.Logf("survey171 synthetic 1080p cold comparison: switches=%d->%d frameRequests=%d->%d, same winner, fourth-frame fallback verified",switches,next,requests,fewer)
}

func TestRelaySurveyBounds171(t *testing.T){
 rows:=surveyFixture171()
 ch:=make(chan int,1)
 n:=Node{lineCmd:ch,info:Info{Route:"Relay",HomeDERP:"tor",PeerHomeDERP:"tor"},surveySeq:65534}
 n.startSurveyLocked(ch)
 pkt:=encodeSurvey(65535,rows)
 for _,bad:=range [][]byte{nil,pkt[:2],pkt[:5],append(pkt,1),make([]byte,38),
  {255,255,0,2,0,0},{255,255,0,2,0,8,0,2,0,7},{255,255,3,232,0,8},
  {255,255,0,2,8,0},encodeSurvey(1,rows)}{
  n.ReportSurvey(bad)
  if n.surveyHints!=nil{t.Fatal("bad survey",bad)}
 }
 n.startSurveyLocked(ch)
 n.ReportSurvey(pkt)
 if n.info.RouteSurvey!=1||n.surveyHints!=nil{t.Fatal("old token")}
 n.ReportSurvey(encodeSurvey(1,rows))
 n.ReportSurvey(encodeSurvey(1,[]RelayLine{{ID:2,MS:1}}))
 if n.takeSurvey(make(chan int))!=nil||n.takeSurvey(ch)[2]!=8||n.takeSurvey(ch)!=nil{t.Fatal("session isolation")}
 var out=make(chan []byte,1)
 out<-pkt
 var wire wireSink
 if sendSurvey(&wire,out)!=nil{t.Fatal("packet")}
 if wire.payload.Len()!=len(pkt)+4||wire.payload.Bytes()[0]!=22{t.Fatal("header")}
 for _,tc:=range []struct{total,first int;h map[int]int;want int}{
  {90,75,map[int]int{2:130,3:15,4:8},2},
  {90,64,map[int]int{2:7,3:5},-1},
  {90,79,map[int]int{2:110,3:200},-1},
  {180,160,map[int]int{2:7},-1},
  {180,160,map[int]int{2:10,3:90},1},
 }{
  if got:=twoEndTrial(rows,tc.h,"tor","tor",false,tc.total,tc.first);got!=tc.want{t.Fatal(tc,got)}
 }
 rows[0].managed=true
 rows[1].endpoints[0].host="node.invalid"
 for i:=0;i<14;i++{rows=append(rows,RelayLine{ID:12+i,Code:"a",endpoints:[]relayEndpoint{{host:"derp3.tailscale.com"}}})}
 selected:=surveyRows(rows,"tor")
 if len(selected)!=8||len(encodeSurvey(1,append(rows,rows...)))!=34{t.Fatal("budget")}
 for _,row:=range selected{if row.ID<=2||len(row.endpoints)!=1{t.Fatal("unapproved survey",row)}}
}
