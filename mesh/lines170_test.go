package mesh

import (
 "context"
 "testing"
 "time"
)

// The fastest local HTTPS region is deliberately the worst return
// path. Keep the *same* 1080p timings for both passes, changing only
// whether previous, completed route measurements are available.
func TestRelayReconfirm170(t *testing.T){
 for _,paired:=range []bool{false,true}{
  run:=func(history routeHistory,stale bool)([]homeChoice,int,[]RelayLine){
   t.Helper()
   rows:=[]RelayLine{{ID:1,Code:"sea",managed:true},{ID:2,Code:"hkg",MS:24},{ID:3,Code:"tpe",MS:40},{ID:4,Code:"sin",MS:75,managed:true}}
   codes:=[]string{"sea","sea","hkg","tpe","sin"}
   history.order(rows,"sea",time.Now())
   ch:=make(chan int,1)
   n:=Node{lineCmd:ch,info:Info{Route:"Relay",HomeDERP:"sea",PeerHomeDERP:"tor"}}
   ctx,stop:=context.WithTimeout(context.Background(),5*time.Second)
   defer stop()
   var attempts []homeChoice
   apply:=func(c homeChoice)bool{
    attempts=append(attempts,c)
    n.mu.Lock();defer n.mu.Unlock()
    n.info.HomeDERP,n.info.PeerHomeDERP,n.info.PairRegion=codes[c.id],"tor",0
    if c.paired{n.info.PeerHomeDERP,n.info.PairRegion=codes[c.id],c.id}
    return true
   }
   finished:=make(chan int,1)
   go func(){
    tick:=time.NewTicker(time.Millisecond);defer tick.Stop()
    count,preferred:=0,0
    for{
     select{case <-ctx.Done():finished<-count;return;case <-tick.C:}
     n.mu.Lock()
     ticket,code,pair:=n.info.FrameTicket,n.info.HomeDERP,n.info.PairRegion
     n.mu.Unlock()
     if ticket==0{continue}
     count++
     ms,first:=690,560
     switch{
     case code=="sea"&&pair==0:ms,first=600,550
     case code=="sin"&&(pair==4)==paired:
      preferred++
      ms,first=46,36
      if stale&&preferred==4{ms,first=130,110}
     case stale&&code=="tpe"&&pair==3:ms,first=44,33
     }
     n.ReportTimedFrame(ticket,ms,32028,1920,1080,2,first)
    }
   }()
   policy:=routeTrialPolicy{automatic:true,settleTick:time.Millisecond,history:history}
   result:=n.comparePathOutcome(ctx,ch,rows,"sea",homeChoice{},apply,4,true,policy)
   ended:=ctx.Err()
   stop()
   count:=<-finished
   winner:=homeChoice{4,paired}
   if stale{winner=homeChoice{3,true}}
   if ended!=nil||!result.target||result.notice!="compared"||len(attempts)==0||attempts[len(attempts)-1]!=winner{
    t.Fatal(ended,paired,stale,result,attempts,rows)
   }
   for _,l:=range rows{
    if l.ID==winner.id&&l.Samples==4&&l.measuredPair==winner.paired&&l.FrameMS<=50{return attempts,count,rows}
   }
   t.Fatal("winner lacks four fresh samples",rows)
   return nil,0,nil
  }
  before,cold,rows:=run(nil,false)
  history:=routeHistory{}
  history.record(rows,time.Now())
  after,warm,_:=run(history,false)
  retry,n,_:=run(history,true)
  if len(before)<=len(after)||len(after)!=1||cold<=warm||warm!=6||len(retry)<=1||n<10||retry[0]!=after[0]{
   t.Fatal(before,cold,after,warm,retry,n)
  }
  t.Logf("route170 synthetic 1080p paired=%v switches=%d->%d requests=%d->%d changed fourth sample rejects old winner",paired,len(before),len(after),cold,warm)
 }
}

func TestRelayRegionalOrdering170(t *testing.T){
 rows:=[]RelayLine{{ID:1,Code:"tok",MS:1,managed:true},{ID:2,Code:"hkg",MS:19},{ID:3,Code:"tpe",MS:18},{ID:4,Code:"sin",MS:3}}
 if regionalPairFirst(rows,"tok","hkg",80,65)!=0||regionalPairFirst(rows,"tok","tok",80,59)!=0||
    regionalPairFirst(rows,"tok","tok",79,65)!=0||regionalPairFirst(rows,"tok","tok",80,60)!=1||rows[0].ID!=3{t.Fatal(rows)}
 now:=time.Now()
 for _,tc:=range []struct{id,samples int;age time.Duration;ok bool}{
  {3,4,time.Minute,true},{3,3,time.Minute,false},{5,4,time.Minute,false},
  {3,4,16*time.Minute,false},{3,4,-time.Second,false},
 }{
  history:=routeHistory{"tpe":{id:tc.id,samples:tc.samples,paired:true,worst:47,cost:58,at:now.Add(-tc.age)}}
  history.order(rows,"tok",now)
  i,c:=history.preferredTrial(rows,"tok","tok",homeChoice{},150,180)
  if (i>=0)!=tc.ok||i>=0&&(c!=(homeChoice{3,true})||rows[i].Samples!=0||rows[i].FrameMS!=0){t.Fatal(tc,i,c,rows)}
 }
}
