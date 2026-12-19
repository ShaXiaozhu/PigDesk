package mesh

import (
 "context"
 "io"
 "net/http"
 "regexp"
 "sort"
 "strconv"
 "strings"
 "sync"
 "time"

 "tailscale.com/client/local"
 "tailscale.com/tailcfg"
)

// A preference is local to this embedded node, not a command to the peer.
// Only accept public TLS endpoints advertised in the current network map.
type RelayLine struct {
 ID, MS int
 Code, Name string
 host string
}
var publicDERP=regexp.MustCompile(`^derp[0-9]+[a-z]*\.tailscale\.com$`)
func relayLines(dm *tailcfg.DERPMap)[]RelayLine{
 var out []RelayLine
 if dm==nil{return nil}
 for id,r:=range dm.Regions{
  if r==nil||id<=0||r.RegionID!=id||r.Avoid||r.NoMeasureNoHome{continue}
  for _,d:=range r.Nodes{
   if d!=nil&&!d.STUNOnly&&(d.DERPPort==0||d.DERPPort==443)&&publicDERP.MatchString(d.HostName){
    out=append(out,RelayLine{id,0,r.RegionCode,r.RegionName,d.HostName})
    break
   }
  }
 }
 sort.Slice(out,func(i,j int)bool{return out[i].ID<out[j].ID})
 return out
}

func sampleLine(ctx context.Context,c *http.Client,host string)int{
 ctx,cancel:=context.WithTimeout(ctx,3500*time.Millisecond)
 defer cancel()
 // Warm TLS, then penalize jitter by taking the slower of two warm samples.
 score:=1
 for i:=0;i<3;i++{
  req,err:=http.NewRequestWithContext(ctx,"GET","https://"+host+"/derp/latency-check",nil)
  if err!=nil{return -1}
  start:=time.Now()
  res,err:=c.Do(req)
  if err!=nil{return -1}
  n,err:=io.Copy(io.Discard,io.LimitReader(res.Body,1025))
  res.Body.Close()
  if err!=nil||n>1024||res.StatusCode!=204&&res.StatusCode!=200{return -1}
  if i!=0{score=max(score,int(time.Since(start).Milliseconds()))}
 }
 return score
}
func testLines(ctx context.Context,lines []RelayLine){
 tr:=&http.Transport{MaxIdleConns:6,ForceAttemptHTTP2:true}
 defer tr.CloseIdleConnections()
 client:=&http.Client{Transport:tr,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 jobs:=make(chan int,len(lines))
 for i:=range lines{jobs<-i}
 close(jobs)
 var wg sync.WaitGroup
 for range 5{
  wg.Add(1)
  go func(){
   defer wg.Done()
   for i:=range jobs{if ctx.Err()!=nil{return};lines[i].MS=sampleLine(ctx,client,lines[i].host)}
  }()
 }
 wg.Wait()
 sort.SliceStable(lines,func(i,j int)bool{
  a,b:=lines[i].MS,lines[j].MS
  return a>0&&(b<=0||a<b)
 })
}
func betterLine(lines []RelayLine,home string)int{
 if len(lines)==0||lines[0].MS<=0{return 0}
 best:=lines[0]
 for _,v:=range lines{
  if v.Code==home&&v.ID!=best.ID&&v.MS>0&&v.MS-best.MS>=30&&best.MS*5<=v.MS*4{return best.ID}
 }
 return 0
}

func preferLine(ctx context.Context,lc *local.Client,id int)error{
 ctx,stop:=context.WithTimeout(ctx,3*time.Second)
 defer stop()
 if err:=lc.DebugActionBody(ctx,"force-prefer-derp",strings.NewReader(strconv.Itoa(id)));err!=nil{return err}
 return lc.DebugAction(ctx,"restun")
}

// -1 refresh, -2 measure, 0 native automatic, positive = map ID.
// -3 is an internal request after sustained slow probes, -4 a handoff.
func(n *Node)Line(cmd int)bool{
 n.mu.Lock()
 defer n.mu.Unlock()
 if n.lineCmd==nil||n.info.LineBusy||cmd< -4{return false}
 if cmd< -2&&(n.info.ManualLine!=0||cmd== -3&&n.info.Route!="Relay"){return false}
 select{
 case n.lineCmd<-cmd:n.info.LineBusy=true;n.info.LineError=false;return true
 default:return false
 }
}
func(n *Node)lineWorker(ctx context.Context,ch chan int){
 n.lineLock.Lock()
 defer n.lineLock.Unlock()
 var lc *local.Client
 var last time.Time
 pinned:=0
 defer func(){
  if lc!=nil&&pinned!=0{preferLine(context.Background(),lc,0)}
  n.mu.Lock()
  if n.lineCmd==ch{n.lineCmd=nil;n.info.LineBusy=false;n.info.ManualLine=0;n.info.PreferredLine=0}
  n.mu.Unlock()
 }()
 for{
  var cmd int
  select{case <-ctx.Done():return;case cmd=<-ch:}
  if ctx.Err()!=nil{return}
  n.mu.Lock()
  manual,home:=n.info.ManualLine,n.info.HomeDERP
  n.mu.Unlock()
  var rows []RelayLine
  var trial lineTrial
  ok:=func()bool{
   var err error
   lc,err=n.server.LocalClient()
   if err!=nil{return false}
   apply:=func(id int)bool{
    if id>0{pinned=id}
    if preferLine(ctx,lc,id)!=nil{
     if preferLine(context.Background(),lc,0)==nil{pinned=0;manual=0}
     return false
    }
    pinned=id
    return true
   }
   if cmd==0||cmd== -4{
    if cmd==0{last=time.Now()}
    if !apply(0){return false}
    manual=0
    return true
   }
   if cmd== -3{
    if pinned!=0&&time.Since(last)>=time.Minute{return apply(0)}
    if time.Since(last)<3*time.Minute{return true}
    last=time.Now()
   }
   limit,cancel:=context.WithTimeout(ctx,3*time.Second)
   dm,err:=lc.CurrentDERPMap(limit)
   cancel()
   list:=relayLines(dm)
   if err!=nil||len(list)==0{return false}
   if cmd>0{
    for _,l:=range list{if l.ID==cmd{
     if !apply(cmd){return false}
     manual=cmd
     return true
    }}
    return false
   }
   // Limit automatic traffic on mobile networks. Manual tests include the entire list.
   if cmd== -3{
    switch home{
    case "hkg","tok","sin","osa","tpe","sel","syd","blr","bkk":
     shortlist:=make([]RelayLine,0,8)
     for _,v:=range list{
      if v.Code==home||v.Code=="hkg"||v.Code=="tok"||v.Code=="sin"||v.Code=="osa"||v.Code=="tpe"||v.Code=="sel"{shortlist=append(shortlist,v)}
     }
     if len(shortlist)>=2{list=shortlist}
    }
   }
   rows=list
   if cmd== -1{return true}
   limit,stop:=context.WithTimeout(ctx,24*time.Second)
   defer stop()
   testLines(limit,rows)
   n.mu.Lock()
   baseline:=n.info.PathMS
   eligible:=n.info.Route=="Relay"&&n.info.HomeDERP==home&&n.info.PathMS>=180
   n.mu.Unlock()
   if eligible&&manual==0&&ctx.Err()==nil{
    if id:=betterLine(rows,home);id!=0{
     if !apply(id){return false}
     last=time.Now()
     trial=lineTrial{start:last,baseline:baseline,code:rows[0].Code}
     return true
    }
   }
   return rows[0].MS>0
  }()
  n.mu.Lock()
  if n.lineCmd==ch{
   if rows!=nil{n.info.Lines=rows}
   if manual!=0||pinned==0||!trial.start.IsZero(){n.trial=trial}
   n.info.ManualLine=manual
   n.info.PreferredLine=pinned
   n.info.LineBusy=false
   n.info.LineError=!ok
  }
  n.mu.Unlock()
 }
}

// A good local HTTPS score can still hide a poor cross-carrier path.
// Check three subsequent peer probes, allowing time for the new home
// to be announced. Never undo an explicit manual preference.
type lineTrial struct{
 start time.Time
 baseline, count, wins int
 code string
}
func(t *lineTrial)done(now time.Time,home string,ms int)(bool,bool){
 if t.start.IsZero()||now.Sub(t.start)<5*time.Second{return false,false}
 if now.Sub(t.start)>=50*time.Second{return true,false}
 if home!=t.code{return false,false}
 t.count++
 if ms>0&&ms+20<=t.baseline&&ms*10<=9*t.baseline{t.wins++}
 return t.count>=3,t.wins>=2
}
func(n *Node)checkTrialLocked(){
 if n.info.LineBusy||n.lineCmd==nil||n.info.ManualLine!=0{return}
 if done,keep:=n.trial.done(time.Now(),n.info.HomeDERP,n.info.PathMS);done{
  if !keep{
   select{case n.lineCmd<- -4:n.info.LineBusy=true;default:return}
  }
  n.trial=lineTrial{}
 }
}
