package mesh

import (
 "context"
 "testing"
 "time"
)

func TestRelayCandidateWait163(t *testing.T){
 for _,v:=range []struct{automatic bool;ms int;want time.Duration}{
  {false,45,24*time.Second},{false,500,24*time.Second},
  {true,0,24*time.Second},{true,501,8*time.Second},{true,9000,8*time.Second},
  {true,45,8*time.Second},{true,500,8*time.Second},
 }{if got:=routeFrameWait(v.automatic,v.ms);got!=v.want{t.Fatal(v,got)}}
 p:=routeTrialPolicy{automatic:true,fastWait:time.Millisecond}
 if p.candidateWait(50)!=time.Millisecond||p.candidateWait(501)!=time.Millisecond||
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

// Four unresponsive candidates must not consume the automatic budget
// when the current line is extremely slow. This test uses only
// synthetic reply times and a shortened wall-clock trial window. Give
// the fifth distinct region four comparable 1080p frames before
// considering any optional paired route. Cancellation preserves it.
func TestRelaySlowBaselineFirstPass163(t *testing.T){
 rows:=[]RelayLine{{ID:1,Code:"base"},{ID:2,Code:"dead-a"},{ID:3,Code:"dead-b"},{ID:4,Code:"dead-c"},{ID:5,Code:"dead-d"},{ID:6,Code:"target"},{ID:7,Code:"last"}}
 ch:=make(chan int,1)
 n:=Node{lineCmd:ch,info:Info{HomeDERP:"base",PeerHomeDERP:"base",Route:"Relay"}}
 ctx,stop:=context.WithTimeout(context.Background(),3*time.Second);defer stop()
 current:=homeChoice{}
 var attempts []homeChoice
 apply:=func(c homeChoice)bool{
  attempts=append(attempts,c);current=c
  n.mu.Lock()
  n.info.HomeDERP="base"
  for _,l:=range rows{if l.ID==c.id{n.info.HomeDERP=l.Code;break}}
  n.info.PairRegion=0;n.info.PeerHomeDERP="base"
  if c.paired{n.info.PairRegion=c.id;n.info.PeerHomeDERP=n.info.HomeDERP}
  n.mu.Unlock()
  // All six primary trials must precede the optional variants.
  if c==(homeChoice{2,true}){stop()}
  return true
 }
 done:=make(chan struct{})
 go func(){
  defer close(done)
  tick:=time.NewTicker(time.Millisecond);defer tick.Stop()
  for{
   select{case <-ctx.Done():return;case <-tick.C:}
   n.mu.Lock();ticket,home:=n.info.FrameTicket,n.info.HomeDERP;n.mu.Unlock()
   if ticket==0{continue}
   switch home{
   case "base":n.ReportTimedFrame(ticket,1600,100000,1920,1080,2,1000)
   case "target":n.ReportTimedFrame(ticket,44,100000,1920,1080,2,20)
   }
  }
 }()
 result:=n.comparePathOutcome(ctx,ch,rows,"base",homeChoice{},apply,6,true,routeTrialPolicy{automatic:true,fastWait:80*time.Millisecond,settleTick:time.Millisecond})
 stopped:=ctx.Err()
 stop();<-done
 want:=[]homeChoice{{2,false},{3,false},{4,false},{5,false},{6,false},{7,false},{2,true},{6,false}}
 if result.notice!="compared"||!result.target||current!=(homeChoice{6,false})||
    rows[5].Samples!=4||rows[5].FrameMS!=44||len(attempts)!=len(want)||stopped!=context.Canceled{
  t.Fatal("late candidate not confirmed",result,current,rows,attempts,stopped)
 }
 for i,c:=range want{if attempts[i]!=c{t.Fatal("region order",attempts)}}
 for _,i:=range []int{1,2,3,4,6}{
  if rows[i].tried||rows[i].Samples!=0||rows[i].FrameMS!=0{t.Fatal("expired local trial was treated as measured route failure",rows[i])}
 }
 if routeRetryDelay(result,stopped,true)!=4*time.Minute{t.Fatal("confirmed target cooldown")}
 t.Log("synthetic slow baseline (1600ms): fifth distinct route receives four unchanged 1080p samples before optional variants")
}

// Full-window fallback is retained for a genuinely slower but still better
// line. A local short ticket expiry must neither fabricate a -1 timeout
// nor mark this region failed. Emit the real replies after the shorter
// deadline and interrupt the optional retry after a measured win.
func TestRelayDeferredSlowFallback163(t *testing.T){
 rows:=[]RelayLine{{ID:1,Code:"base"},{ID:2,Code:"slow-but-better"}}
 ch:=make(chan int,1)
 n:=Node{lineCmd:ch,info:Info{HomeDERP:"base",PeerHomeDERP:"base",Route:"Relay"}}
 ctx,stop:=context.WithTimeout(context.Background(),3*time.Second);defer stop()
 current:=homeChoice{}
 var attempts []homeChoice
 retrying:=false
 apply:=func(c homeChoice)bool{
  attempts=append(attempts,c);current=c
  n.mu.Lock()
  if c.id==2{n.info.HomeDERP=rows[1].Code}else{n.info.HomeDERP="base"}
  n.info.PeerHomeDERP="base";n.info.PairRegion=0
  if c.paired{n.info.PeerHomeDERP=n.info.HomeDERP;n.info.PairRegion=c.id}
  retrying=len(attempts)==3
  n.mu.Unlock()
  if len(attempts)==4{stop()}
  return true
 }
 done:=make(chan struct{})
 go func(){
  defer close(done)
  tick:=time.NewTicker(time.Millisecond);defer tick.Stop()
  var observed int
  var when time.Time
  for{
   select{case <-ctx.Done():return;case <-tick.C:}
   n.mu.Lock();ticket,home,retry:=n.info.FrameTicket,n.info.HomeDERP,retrying;n.mu.Unlock()
   if ticket==0{continue}
   if home=="base"{n.ReportTimedFrame(ticket,2000,100000,1920,1080,2,1200);continue}
   if !retry{continue}
   if ticket!=observed{observed=ticket;when=time.Now();continue}
   if time.Since(when)<100*time.Millisecond{continue}
   n.ReportTimedFrame(ticket,600,100000,1920,1080,2,300)
  }
 }()
 result:=n.comparePathOutcome(ctx,ch,rows,"base",homeChoice{},apply,1,true,routeTrialPolicy{automatic:true,fastWait:40*time.Millisecond,settleTick:time.Millisecond})
 stopped:=ctx.Err()
 stop();<-done
 want:=[]homeChoice{{2,false},{2,true},{2,false},{2,true},{2,false}}
 if result.notice!="compared"||result.target||current!=(homeChoice{2,false})||rows[1].tried||
    rows[1].Samples!=2||rows[1].FrameMS!=600||len(attempts)!=len(want)||stopped!=context.Canceled{
  t.Fatal("lost legitimate slow fallback",result,current,rows,attempts,stopped)
 }
 for i,c:=range want{if attempts[i]!=c{t.Fatal("fallback order",attempts)}}
 if routeRetryDelay(result,stopped,true)!=20*time.Second{t.Fatal("interruption hid unfinished discovery behind four minute cooldown")}
 t.Log("synthetic full-window fallback: short misses neutral, measured 600ms winner retained on interaction cancellation, retry cooldown 20s")
}

func TestRelayUnfinishedRouteCooldown163(t *testing.T){
 for _,v:=range []struct{result routeCompareOutcome;ended error;detour bool;want time.Duration}{
  {routeCompareOutcome{"compared",false},context.Canceled,false,20*time.Second},
  {routeCompareOutcome{"recovered",false},context.Canceled,true,20*time.Second},
  {routeCompareOutcome{"compared",false},context.DeadlineExceeded,true,45*time.Second},
  {routeCompareOutcome{"compared",true},context.Canceled,true,4*time.Minute},
  {routeCompareOutcome{"recovered",true},context.DeadlineExceeded,true,4*time.Minute},
  {routeCompareOutcome{"compared",false},nil,true,4*time.Minute},
  {routeCompareOutcome{"stalled",false},nil,true,45*time.Second},
 }{
  if got:=routeRetryDelay(v.result,v.ended,v.detour);got!=v.want{t.Fatal(v,got)}
 }
}

// Reproduce the old worker finishing after startPath has replaced its
// channel and cleared the cooldown. The obsolete command and completion
// must not change the replacement's state or clear its cancel callback.
// No timing, actual worker connection or network access is needed.
func TestRelayLineSessionCooldown163(t *testing.T){
 old,newSession:=make(chan int,1),make(chan int,1)
 now:=time.Unix(1234,0)
 oldCtx,oldStop:=context.WithCancel(context.Background());defer oldStop()
 activeCtx,activeStop:=context.WithCancel(context.Background());defer activeStop()
 cancelledCtx,cancelledStop:=context.WithCancel(context.Background());cancelledStop()
 n:=Node{lineCmd:old,info:Info{ManualLine:7}}
 n.mu.Lock()
 manual,ok:=n.beginLineCommandLocked(oldCtx,old,-3,now)
 if !ok||manual!=7||!n.nextCompare.Equal(now.Add(4*time.Minute)){t.Fatal("current command not admitted")}
 // Same fields that startPath updates under n.mu.
 n.lineCmd=newSession;n.nextCompare=time.Time{};n.cancelCompare=activeStop;n.info.ManualLine=9
 oldStop()
 if _,ok:=n.beginLineCommandLocked(oldCtx,old,-3,now);ok{t.Fatal("obsolete command admitted")}
 if _,ok:=n.beginLineCommandLocked(context.Background(),old,-3,now);ok{t.Fatal("wrong channel admitted even with live context")}
 if _,ok:=n.beginLineCommandLocked(cancelledCtx,newSession,-3,now);ok{t.Fatal("cancelled current session admitted")}
 n.finishLineCompareLocked(oldCtx,old,-3,routeCompareOutcome{"compared",false},context.Canceled,true,now)
 n.finishLineCompareLocked(context.Background(),old,-3,routeCompareOutcome{"compared",true},nil,true,now)
 if !n.nextCompare.IsZero()||n.cancelCompare==nil||n.info.ManualLine!=9{t.Fatal("new session corrupted")}
 n.cancelCompare()
 if activeCtx.Err()!=context.Canceled{t.Fatal("wrong cancellation callback was retained")}
 n.cancelCompare=func(){}
 manual,ok=n.beginLineCommandLocked(context.Background(),newSession,-3,now)
 if !ok||manual!=9{t.Fatal("replacement session not admitted")}
 n.finishLineCompareLocked(context.Background(),newSession,-3,routeCompareOutcome{"compared",false},context.Canceled,false,now.Add(time.Second))
 if n.cancelCompare!=nil||!n.nextCompare.Equal(now.Add(21*time.Second)){t.Fatal("current comparison cooldown not assigned")}
 n.mu.Unlock()

 // The serialized lineWorker may acquire lineLock only after its
 // selected session has gone. It must return before using LocalClient.
 // A nil server is deliberate: these rejected workers must not touch it.
 n.lineWorker(context.Background(),old)
 n.mu.Lock()
 if n.lineCmd!=newSession||!n.nextCompare.Equal(now.Add(21*time.Second)){t.Fatal("obsolete worker overwrote state")}
 n.mu.Unlock()
 n.lineWorker(cancelledCtx,newSession)
 n.mu.Lock();defer n.mu.Unlock()
 if n.lineCmd!=nil{t.Fatal("cancelled owned worker failed to clean up")}
}
