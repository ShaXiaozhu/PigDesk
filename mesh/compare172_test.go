package mesh

import(
 "context"
 "fmt"
 "crypto/sha256"
 "bytes"
 "slices"
 "runtime"
 "testing"
 "time"
)

func TestCompareRoutes172(t *testing.T){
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
     attempts[0]!=(homeChoice{2,true})||
     attempts[len(attempts)-1]!=(homeChoice{want,true}){t.Fatal(err,second,unstable,result,attempts,rows)}
  for _,r:=range rows{if r.ID==want&&r.measuredPair&&(unstable||r.Samples==4){return len(attempts),count}}
  t.Fatal("unconfirmed result",rows)
  return 0,0
 }
 before,old:=run(false,false)
 after,next:=run(true,false)
 fallback,_:=run(true,true)
 if fallback<=2{t.Fatal("unstable relay kept",fallback)}
 fmt.Printf("ROUTES172 missingLegChanges=%d missingLegFrames=%d completeLegChanges=%d completeLegFrames=%d fourthRejected=true\n",before,old,after,next)

}

type sink172 struct{
 wireSink
 start time.Time
 first int64
}
func(s *sink172)Write(p []byte)(int,error){
 if s.calls==0{s.first=time.Since(s.start).Microseconds()}
 return s.wireSink.Write(p)
}
func TestCompareCodec172(t *testing.T){
 for scene,frames:=range split163Fixture(){
  var w relayWriter
  var ref [2][]byte
  var lead,total []int64
  var sink sink172
  for i:=0;i<108;i++{
   p:=frames[i%2]
   sink.payload.Reset()
   sink.calls=0
   sink.start=time.Now()
   n,e:=w.bands(&sink,&videoWriter{},p)
   elapsed:=time.Since(sink.start).Microseconds()
   if e!=nil||n!=sink.payload.Len(){t.Fatal(e,n)}
   if i<2{
    ref[i]=bytes.Clone(sink.payload.Bytes())
    raw:=make([]byte,len(p.bands.pixels))
    if !decodeFullCodec163(ref[i],raw,DecodeInk)||!bytes.Equal(raw,p.bands.pixels){t.Fatal("pixel mismatch")}
   }
   if !bytes.Equal(ref[i%2],sink.payload.Bytes()){t.Fatal("different wire output")}
   if i>=8{lead=append(lead,sink.first);total=append(total,elapsed)}
  }
  slices.Sort(lead);slices.Sort(total)
  fmt.Printf("CODEC172 scene=%s procs=%d frames=100 firstUs=%d medianUs=%d p95Us=%d digest=%x pixels=true\n",split163Scenes[scene],runtime.GOMAXPROCS(0),lead[49],total[49],total[94],sha256.Sum256(append(ref[0],ref[1]...)))
 }
}
