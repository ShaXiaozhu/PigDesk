package mesh

import (
 "context"
 "testing"
 "time"
)

func TestRelayCandidateWait163(t *testing.T){
 for _,v:=range []struct{automatic bool;ms int;want time.Duration}{
  {false,45,24*time.Second},{false,500,24*time.Second},
  {true,0,24*time.Second},{true,501,24*time.Second},{true,9000,24*time.Second},
  {true,45,8*time.Second},{true,500,8*time.Second},
 }{if got:=routeFrameWait(v.automatic,v.ms);got!=v.want{t.Fatal(v,got)}}
 p:=routeTrialPolicy{automatic:true,fastWait:time.Millisecond}
 if p.candidateWait(50)!=time.Millisecond||p.candidateWait(501)!=24*time.Second||
    (routeTrialPolicy{fastWait:time.Millisecond}).candidateWait(50)!=24*time.Second{
  t.Fatal("short deadline escaped confirmed fast automatic candidate policy")
 }
}

// Use a short injected candidate deadline and the real ticket/route gate.
// An unresponsive independent region cannot monopolize both modes. Give
// the next region a primary trial, ignore the late old ticket, then cancel
// during an optional paired trial and restore the completed measured win.
func TestRelayAutomaticBudget163(t *testing.T){
 rows:=[]RelayLine{{ID:1,Code:"base"},{ID:2,Code:"slow"},{ID:3,Code:"good"}}
 ch:=make(chan int,1)
 n:=Node{lineCmd:ch,info:Info{HomeDERP:"base",PeerHomeDERP:"base",Route:"Relay"}}
 ctx,stop:=context.WithTimeout(context.Background(),10*time.Second)
 defer stop()
 current:=homeChoice{}
 var attempts []homeChoice
 unfinishedSeen:=false
 apply:=func(c homeChoice)bool{
  attempts=append(attempts,c);current=c
  if c==(homeChoice{3,false})&&len(attempts)==2{unfinishedSeen=!rows[1].tried}
  n.mu.Lock()
  n.info.HomeDERP=map[int]string{0:"base",2:"slow",3:"good"}[c.id]
  n.info.PeerHomeDERP="base";n.info.PairRegion=0
  if c.paired{n.info.PairRegion=c.id;n.info.PeerHomeDERP=n.info.HomeDERP}
  n.mu.Unlock()
  if c==(homeChoice{2,true}){stop()}
  return true
 }
 done:=make(chan struct{})
 lateRejected:=make(chan bool,1)
 go func(){
  defer close(done)
  tick:=time.NewTicker(time.Millisecond);defer tick.Stop()
  old:=0
  for{
   select{case <-ctx.Done():return;case <-tick.C:}
   n.mu.Lock();ticket,home:=n.info.FrameTicket,n.info.HomeDERP;n.mu.Unlock()
   if ticket==0{continue}
   if home=="slow"{old=ticket;continue}
   if home=="good"&&old!=0{
    n.ReportTimedFrame(old,1,100000,1920,1080,2,1)
    n.mu.Lock();stillCurrent:=n.info.FrameTicket==ticket;n.mu.Unlock()
    lateRejected<-stillCurrent;old=0
   }
   ms:=100
   if home=="good"{ms=40}
   n.ReportTimedFrame(ticket,ms,100000,1920,1080,2,20)
  }
 }()
 result:=n.comparePathModesPolicy(ctx,ch,rows,"base",homeChoice{},apply,2,true,routeTrialPolicy{automatic:true,fastWait:200*time.Millisecond})
 stop();<-done
 want:=[]homeChoice{{2,false},{3,false},{2,true},{3,false}}
 if result!="compared"||current!=(homeChoice{3,false})||len(attempts)!=len(want)||!unfinishedSeen||rows[1].tried||rows[1].FrameMS!=0||rows[2].Samples!=4||rows[2].FrameMS!=40{
  t.Fatal("lost distinct trial, untried variant or measured winner",result,current,attempts,rows)
 }
 for i,c:=range want{if attempts[i]!=c{t.Fatal("attempt order",attempts)}}
 select{case ok:=<-lateRejected:if !ok{t.Fatal("late ticket cleared the newer sample")};default:t.Fatal("no late ticket checked")}
 n.mu.Lock();defer n.mu.Unlock()
 if n.info.FrameTicket!=0||n.frameResult!=nil{t.Fatal("retained trial ticket")}
 t.Log("synthetic automatic scan: timeout, distinct winning region, cancelled optional pair, winner restored")
}

func TestRelayCancelledSample163(t *testing.T){
 ch:=make(chan int,1)
 n:=Node{lineCmd:ch,info:Info{HomeDERP:"base",Route:"Relay"}}
 ctx,stop:=context.WithCancel(context.Background());defer stop()
 result:=make(chan bool,1)
 go func(){_,ok:=n.frameSampleWithin(ctx,ch,"base",false,fullFrameWait);result<-ok}()
 var ticket int
 until:=time.Now().Add(time.Second)
 for time.Now().Before(until){
  n.mu.Lock();ticket=n.info.FrameTicket;n.mu.Unlock()
  if ticket!=0{break}
  time.Sleep(time.Millisecond)
 }
 if ticket==0{t.Fatal("no started ticket")}
 stop()
 select{case ok:=<-result:if ok{t.Fatal("cancelled sample accepted")};case <-time.After(time.Second):t.Fatal("cancellation not observed")}
 n.ReportTimedFrame(ticket,1,100000,1920,1080,2,1)
 n.mu.Lock();defer n.mu.Unlock()
 if n.info.FrameTicket!=0||n.frameResult!=nil{t.Fatal("late result after cancelled trial")}
}

func TestRelayInvalidBaseline163(t *testing.T){
 ch:=make(chan int,1)
 n:=Node{lineCmd:ch,info:Info{HomeDERP:"base",Route:"Relay"}}
 ctx,stop:=context.WithTimeout(context.Background(),time.Second);defer stop()
 done:=make(chan struct{})
 go func(){
  defer close(done)
  tick:=time.NewTicker(time.Millisecond);defer tick.Stop()
  for{
   select{case <-ctx.Done():return;case <-tick.C:}
   n.mu.Lock();ticket:=n.info.FrameTicket;n.mu.Unlock()
   if ticket!=0{n.ReportFrame(ticket,0,0,0,0,0);return}
  }
 }()
 calls:=0
 result:=n.comparePathModesPolicy(ctx,ch,[]RelayLine{{ID:1,Code:"base"},{ID:2,Code:"next"}},"base",homeChoice{},func(homeChoice)bool{calls++;return true},1,true,routeTrialPolicy{automatic:true,fastWait:time.Millisecond})
 stop();<-done
 if result!="unsupported"||calls!=0{t.Fatal("unknown baseline triggered route switch",result,calls)}
}
