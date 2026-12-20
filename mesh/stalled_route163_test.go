package mesh

import (
 "context"
 "testing"
 "time"
)

// Timeout is not a measured frame and cannot be transferred to a new
// ticket, credited to a changed route, or inferred from an invalid reply.
func TestRelayExplicitTimeout163(t *testing.T){
 for _,tc:=range []struct{name string;peer string;reply frameReply;move bool;want bool}{
  {"valid","base",frameReply{-1,0,1920,1080,2,0},false,true},
  {"unknown-peer","",frameReply{-1,0,1920,1080,2,0},false,false},
  {"mixed-path","base",frameReply{-1,0,1920,1080,2,0},true,false},
  {"ordinary-invalid","base",frameReply{0,0,1920,1080,2,0},false,false},
  {"malformed","base",frameReply{-1,10,1920,1080,2,0},false,false},
  {"invalid-profile","base",frameReply{-1,0,0,1080,2,0},false,false},
 }{
  t.Run(tc.name,func(t *testing.T){
   ch:=make(chan int,1)
   n:=Node{lineCmd:ch,info:Info{Route:"Relay",HomeDERP:"base",PeerHomeDERP:tc.peer}}
   ctx,stop:=context.WithTimeout(context.Background(),2*time.Second);defer stop()
   type result struct{v frameReply;ok bool}
   done:=make(chan result,1)
   go func(){v,ok:=n.frameSampleWithin(ctx,ch,"base",false,time.Second);done<-result{v,ok}}()
   for ctx.Err()==nil{
    n.mu.Lock();id:=n.info.FrameTicket
    if id!=0&&tc.move{n.info.PeerHomeDERP="other"}
    n.mu.Unlock()
    if id!=0{v:=tc.reply;n.ReportTimedFrame(id,v.ms,v.size,v.w,v.h,v.q,v.first);break}
    time.Sleep(time.Millisecond)
   }
   select{case r:=<-done:
    if r.ok||clientProbeTimeout(r.v)!=tc.want{t.Fatal("timeout credit",r,tc.want)}
   case <-ctx.Done():t.Fatal("ticket not completed")}
  })
 }
}

// Explicit baseline stall opens a recovery scan. Neither a different
// resolution nor an unfinished or slow alternate can be retained. The
// first successful fallback needs four samples and the later target
// route wins even with a slower first strip. Baseline remains unscored.
func TestRelayStalledRecovery163(t *testing.T){
 rows:=[]RelayLine{{ID:1,Code:"base"},{ID:2,Code:"different"},{ID:3,Code:"slow"},{ID:4,Code:"fallback"},{ID:5,Code:"target"}}
 ch:=make(chan int,1)
 n:=Node{lineCmd:ch,info:Info{HomeDERP:"base",PeerHomeDERP:"base",Route:"Relay"}}
 ctx,stop:=context.WithTimeout(context.Background(),14*time.Second);defer stop()
 current:=homeChoice{}
 apply:=func(c homeChoice)bool{
  current=c
  n.mu.Lock();n.info.HomeDERP=map[int]string{0:"base",2:"different",3:"slow",4:"fallback",5:"target"}[c.id]
  n.info.PeerHomeDERP="base";n.info.PairRegion=0
  if c.paired{n.info.PairRegion=c.id;n.info.PeerHomeDERP=n.info.HomeDERP}
  n.mu.Unlock()
  if c==(homeChoice{2,true}){stop()}
  return true
 }
 done:=make(chan struct{})
 go func(){
  defer close(done)
  tick:=time.NewTicker(time.Millisecond);defer tick.Stop()
  for{
   select{case <-ctx.Done():return;case <-tick.C:}
   n.mu.Lock();id,home:=n.info.FrameTicket,n.info.HomeDERP;n.mu.Unlock()
   if id==0{continue}
   if home=="base"{n.ReportTimedFrame(id,-1,0,1920,1080,2,0);continue}
   ms,first,w,h:=150,10,1920,1080
   switch home{
   case "different":ms,first,w,h=25,10,1280,720
   case "slow":ms=251
   case "target":ms,first=44,42
   }
   n.ReportTimedFrame(id,ms,100000,w,h,2,first)
  }
 }()
 notice:=n.comparePathModesPolicy(ctx,ch,rows,"base",homeChoice{},apply,4,true,routeTrialPolicy{automatic:true,fastWait:200*time.Millisecond})
 stop();<-done
 if notice!="recovered"||current!=(homeChoice{5,false})||rows[0].FrameMS!=0||rows[1].FrameMS!=0||rows[2].FrameMS!=0||rows[3].Samples!=4||rows[3].FrameMS!=150||rows[4].Samples!=4||rows[4].FrameMS!=44{
  t.Fatal("unconfirmed recovery",notice,current,rows)
 }
 t.Log("synthetic real-timeout recovery: unscored baseline, unchanged 1080p profile, four-sample fallback and target, restored confirmed target")
}

func TestRelayRecoverOnlyFour163(t *testing.T){
 rows:=[]RelayLine{{ID:1,Code:"base"},{ID:2,Code:"other"}}
 ch:=make(chan int,1)
 n:=Node{lineCmd:ch,info:Info{HomeDERP:"base",PeerHomeDERP:"other",Route:"Relay"}}
 ctx,stop:=context.WithTimeout(context.Background(),8*time.Second);defer stop()
 current:=homeChoice{}
 apply:=func(c homeChoice)bool{
  current=c
  n.mu.Lock();defer n.mu.Unlock()
  n.info.PairRegion=c.id
  if c.id==0{n.info.HomeDERP="base"}else if c.id==2{n.info.HomeDERP="other";n.info.PeerHomeDERP="other"}
  return true
 }
 done:=make(chan struct{})
 go func(){
  defer close(done)
  tick:=time.NewTicker(time.Millisecond);defer tick.Stop();count:=0
  for{
   select{case <-ctx.Done():return;case <-tick.C:}
   n.mu.Lock();id,home:=n.info.FrameTicket,n.info.HomeDERP;n.mu.Unlock()
   if id==0{continue}
   if home=="base"{n.ReportTimedFrame(id,-1,0,1920,1080,2,0);continue}
   count++
   if count==4{n.ReportTimedFrame(id,-1,0,1920,1080,2,0)}else{n.ReportTimedFrame(id,45,100000,1920,1080,2,20)}
  }
 }()
 notice:=n.comparePathModesPolicy(ctx,ch,rows,"base",homeChoice{},apply,1,true,routeTrialPolicy{automatic:true,fastWait:200*time.Millisecond})
 stop();<-done
 if notice!="stalled"||current!=(homeChoice{})||rows[1].FrameMS!=0{t.Fatal("retained unfinished alternate",notice,current,rows)}
}
