package mesh

import (
 "context"
 "io"
 "net/http"
 "reflect"
 "regexp"
 "sort"
 "strconv"
 "strings"
 "net"
 "net/netip"
 "time"

 "tailscale.com/client/local"
 "tailscale.com/tailcfg"
)

// Each endpoint applies its own local preference.
// Only accept public TLS endpoints advertised in the current network map.
type relayEndpoint struct{ host string; addrs []string }
type RelayLine struct{
 ID,MS int
 Code,Name string
 Nodes,FrameMS,Jitter,FirstMS,Cost,Samples int
 tried,managed,measuredPair bool
 endpoints []relayEndpoint
}
var publicDERP=regexp.MustCompile(`^derp[a-z0-9-]+\.tailscale\.com$`)

// Regional hints never create endpoints. Only use the current network map.
// Managed regions are selected by ID through tsnet. The HTTPS probe never
// dials a custom hostname or IP.
func nearby(code string)bool{
 switch strings.ToLower(strings.SplitN(code,"-",2)[0]){
 case "hk","hkg","tw","tpe","khh","rmq","cn","pek","pkx","sha","pvg","szx","can","hgh","ctu","wuh","xmn","foc","nkg","hkg1","tpe1","guangzhou","shenzhen","beijing","shanghai","hangzhou","chengdu","nanjing","wuhan","xiamen","fuzhou","chongqing","changsha","dongguan","foshan","guangdong","cmcc","ctcc","cucc":return true
 }
 return false
}
func asia(code string)bool{
 switch code{case "tok","sin","osa","sel","bkk","tyo","syd","bom":return true}
 return nearby(code)
}
func prioritizeRegional(rows []RelayLine,home string){prioritizeForPath(rows,home,false)}
func prioritizeForPath(rows []RelayLine,home string,longPath bool){
 // The current reception region may itself be a detour (e.g. London).
 // Reserve regional trials even if the existing home is outside Asia.
 if !asia(home)&&!longPath{
  found:=false
  for _,l:=range rows{if nearby(l.Code)&&l.MS>0&&l.MS<=180{found=true;break}}
  if !found{return}
 }
 // Preserve the best local candidate, then give untested nearby regions
 // an opportunity even when they have no public HTTPS probe.
 at:=0
 for i,l:=range rows{if l.Code!=home&&l.MS>0{at=i+1;break}}
 if longPath{at=0}
 placed:=0
 // A managed node is already authorized by the current tailnet map.
 // Give these local candidates a real full-frame trial before distant
 // public regions win on the phone's HTTPS RTT alone.
 for j:=at;j<len(rows)&&placed<2;j++{
  l:=rows[j]
  if l.Code==home||!l.managed||(!nearby(l.Code)&&!longPath&&!asia(home)){continue}
  copy(rows[at+1:j+1],rows[at:j])
  rows[at]=l;at++;placed++
 }
 for j:=at;j<len(rows)&&placed<3;j++{
  l:=rows[j]
  if l.Code==home||!nearby(l.Code){continue}
  copy(rows[at+1:j+1],rows[at:j])
  rows[at]=l;at++;placed++
 }
 if !longPath{return}
 // A local RTT ranking can hide the best cross-carrier return path.
 // Reserve one slot per coast, keeping the faster region within each
 // group first. Do not select a winner from these local samples.
 for _,group:=range [][]string{{"tok","sin"},{"lax","sea","sfo"}}{
  for j:=at;j<len(rows);j++{
   l:=rows[j]
   match:=false
   for _,code:=range group{if l.Code==code{match=true;break}}
   if l.Code==home||!match{continue}
   if l.MS<0||l.MS>280{continue}
   copy(rows[at+1:j+1],rows[at:j])
   rows[at]=l;at++
   break
  }
 }
}
func relayLines(dm *tailcfg.DERPMap)[]RelayLine{
 var out []RelayLine
 if dm==nil{return nil}
 for id,r:=range dm.Regions{
  if r==nil||id<=0||r.RegionID!=id||r.Avoid||r.NoMeasureNoHome{continue}
  l:=RelayLine{ID:id,Code:r.RegionCode,Name:r.RegionName}
  for _,d:=range r.Nodes{
   if d==nil||d.STUNOnly||d.InsecureForTests||d.HostName==""{continue}
   if d.DERPPort!=0&&d.DERPPort!=443||!publicDERP.MatchString(d.HostName){
    if id>=900&&id<=999&&d.RegionID==id&&d.DERPPort>=0&&d.DERPPort<=65535{l.Nodes++;l.managed=true}
    continue
   }
   ep:=relayEndpoint{host:d.HostName}
   for _,raw:=range []string{d.IPv4,d.IPv6}{
    ip,err:=netip.ParseAddr(raw)
    if err==nil&&ip.IsGlobalUnicast()&&!ip.Unmap().IsPrivate()&&ip.Zone()==""{
     ep.addrs=append(ep.addrs,net.JoinHostPort(ip.String(),"443"))
    }
   }
   l.endpoints=append(l.endpoints,ep)
  }
  l.Nodes+=len(l.endpoints)
  if l.Nodes>0{out=append(out,l)}
 }
 sort.Slice(out,func(i,j int)bool{return out[i].ID<out[j].ID})
 return out
}

// Race the official map addresses with system DNS. The URL and TLS server
// name always remain the advertised hostname, including on IPv6-only links.
func(ep relayEndpoint)dial(ctx context.Context,network,addr string)(net.Conn,error){
 if addr!=ep.host+":443"{return nil,net.InvalidAddrError(addr)}
 ctx,stop:=context.WithCancel(ctx)
 defer stop()
 type result struct{c net.Conn;e error}
 done:=make(chan result)
 for _,a:=range append([]string{addr},ep.addrs...){
  go func(){
   c,e:=(&net.Dialer{}).DialContext(ctx,network,a)
   select{case done<-result{c,e}:case <-ctx.Done():if c!=nil{c.Close()}}
  }()
 }
 for i:=0;i<=len(ep.addrs);i++{
  select{
  case <-ctx.Done():return nil,ctx.Err()
  case r:=<-done:if r.e==nil||i==len(ep.addrs){return r.c,r.e}
  }
 }
 return nil,context.Canceled
}

func measureEndpoint(ctx context.Context,ep relayEndpoint)int{
 tr:=&http.Transport{DialContext:ep.dial,ForceAttemptHTTP2:true}
 defer tr.CloseIdleConnections()
 client:=&http.Client{Transport:tr,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 return sampleLine(ctx,client,ep.host)
}
func sampleLine(ctx context.Context,c *http.Client,host string)int{
 ctx,cancel:=context.WithTimeout(ctx,1900*time.Millisecond)
 defer cancel()
 // Warm TLS, then measure one warm round trip.
 score:=1
 for i:=0;i<2;i++{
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
func testLines(ctx context.Context,rows []RelayLine){
 scanLines(ctx,rows,measureEndpoint,func(){})
}
func scanLines(ctx context.Context,rows []RelayLine,measure func(context.Context,relayEndpoint)int,progress func()){
 // Only the collector owns rows. Publish immutable snapshots while workers run.
 type task struct{i int;ep relayEndpoint}
 type result struct{i,ms int}
 var todo []task
 for j:=0;;j++{
  before:=len(todo)
  for i,l:=range rows{if j<len(l.endpoints){todo=append(todo,task{i,l.endpoints[j]})}}
  if len(todo)==before{break}
 }
 jobs:=make(chan task,len(todo))
 results:=make(chan result,len(todo))
 for _,t:=range todo{jobs<-t}
 close(jobs)
 for range min(8,len(todo)){
  go func(){
   for t:=range jobs{
    if ctx.Err()!=nil{return}
    results<-result{t.i,measure(ctx,t.ep)}
   }
  }()
 }
 pending:=make([]int,len(rows))
 for _,t:=range todo{pending[t.i]++}
 for range todo{
  select{
  case <-ctx.Done():return
  case r:=<-results:
   pending[r.i]--
   l:=&rows[r.i]
   if r.ms>0&&(l.MS<=0||l.MS>r.ms){l.MS=r.ms}
   if pending[r.i]==0&&l.MS==0{l.MS= -1}
   progress()
  }
 }
}
func rankLines(rows []RelayLine){
 sort.SliceStable(rows,func(i,j int)bool{
  a,b:=rows[i].MS,rows[j].MS
  return a>0&&(b<=0||a<b)
 })
}

// Reuse only successful HTTPS measurements from the same session and map.
// They order candidates. The current session still measures complete
// frames before changing the retained route.
type relayProbeCache struct {
 at time.Time
 derpMap *tailcfg.DERPMap
 measured map[int]int
}

func (c *relayProbeCache) remember(now time.Time, dm *tailcfg.DERPMap, rows []RelayLine) {
 measured := make(map[int]int)
 for _, line := range rows {
  if line.MS > 0 {
   measured[line.ID] = line.MS
  }
 }
 *c = relayProbeCache{}
 if len(measured) >= 2 {
  *c = relayProbeCache{at: now, derpMap: dm, measured: measured}
 }
}

func (c *relayProbeCache) reuse(now time.Time, dm *tailcfg.DERPMap, rows []RelayLine) bool {
 // Cover the existing four-minute cooldown plus a bounded automatic
 // comparison, with a short margin for the app's next idle trigger.
 age := now.Sub(c.at)
 if len(c.measured) < 2 || dm == nil || age < 0 || age >= 7*time.Minute || !reflect.DeepEqual(c.derpMap, dm) {
  return false
 }
 for i := range rows {
  rows[i].MS = c.measured[rows[i].ID]
 }
 return true
}

func preferLine(ctx context.Context,lc *local.Client,id int)error{
 ctx,stop:=context.WithTimeout(ctx,3*time.Second)
 defer stop()
 if err:=lc.DebugActionBody(ctx,"force-prefer-derp",strings.NewReader(strconv.Itoa(id)));err!=nil{return err}
 return lc.DebugAction(ctx,"restun")
}


// Manual commands supersede an automatic comparison. Never interrupt the
// desktop stream or apply a provisional preference to the following session.
func(n *Node)Line(cmd int)bool{
 n.mu.Lock()
 defer n.mu.Unlock()
 return n.lineLocked(cmd)
}

// Caller holds n.mu so a route observation and its queued command can
// stay associated with the same selected connection.
func(n *Node)lineLocked(cmd int)bool{
 if cmd== -5{
  n.lastInput=time.Now()
  if n.cancelCompare!=nil{n.cancelCompare()}
  return true
 }
 if n.lineCmd==nil||cmd< -4{return false}
 if cmd== -4&&n.lineResetPending{return true}
 if n.info.PeerRelayed&&(cmd== -3||cmd>0){return false}
 if n.info.LineBusy&&cmd== -2&&n.info.LineNotice=="scan"{return true}
 if cmd< -2&&n.info.ManualLine!=0{return false}
 if cmd== -3&&(time.Since(n.lastInput)<3*time.Second||n.info.Route!="Relay"||n.info.LineBusy||n.info.Comparing||time.Now().Before(n.nextCompare)){return false}
 if n.info.LineBusy&&cmd!= -4{return false}
 select{
 case n.lineCmd<-cmd:
  if cmd== -4{n.lineResetPending=true}
  if n.cancelCompare!=nil{n.cancelCompare()}
  n.info.LineBusy=true;n.info.LineError=false;n.info.LineNotice=""
  if cmd== -2||cmd== -3{n.info.LineNotice="scan"}
  return true
 default:return false
 }
}

type frameReply struct{ms,size,w,h,q,first int}
// -1 is an explicit timeout reported by the current controller after a
// started refresh on the same actual relay path. It is not a latency
// sample. In particular, 0 (unsupported/invalid/cancelled) or a native
// ticket deadline alone must never be interpreted as evidence of a stall.
func clientProbeTimeout(v frameReply)bool{
 return v.ms== -1&&v.size==0&&v.first==0&&v.w>=2&&v.h>=2&&v.w<=3840&&v.h<=3840&&v.w*v.h<=8294400&&v.q>=0&&v.q<=3
}
func sameFrameProfile(a,b frameReply)bool{return a.w==b.w&&a.h==b.h&&a.q==b.q}
const fullFrameWait=24*time.Second
// A fallback for a genuinely stalled baseline is not proof of 50 ms.
// Require four full frames within this conservative response bound at
// the unchanged display/quality profile before retaining an alternate.
const stalledRecoveryLimit=250
// The controller may defer a new ticket for four seconds and polls it
// every 500 ms. An eight-second *first pass* leaves room for this delay
// and a competitive full-frame span, even on a very slow baseline.
// Otherwise four unanswered regions can exhaust a 100 s automatic scan
// before a fifth candidate gets a trial. A short miss is inconclusive,
// not a timeout report; reserve the full deadline for any slow-path
// fallback after the first pass. Baseline and manual trials stay full.
func routeFrameWait(automatic bool,baseline int)time.Duration{
 if automatic&&baseline>0{return 8*time.Second}
 return fullFrameWait
}
type routeTrialPolicy struct{
 automatic bool
 fastWait,settleTick time.Duration
 history routeHistory
}
func(p routeTrialPolicy)candidateWait(worst int)time.Duration{
 wait:=routeFrameWait(p.automatic,worst)
 // Tests may use a short deterministic deadline instead of a real 8 s
 // wait. Never shorten the baseline or a manual comparison.
 if wait<fullFrameWait&&p.fastWait>0{return min(wait,p.fastWait)}
 return wait
}
func(n *Node)ReportFrame(ticket,ms,size,w,h,q int){n.ReportTimedFrame(ticket,ms,size,w,h,q,0)}
func(n *Node)ReportTimedFrame(ticket,ms,size,w,h,q,first int){
 v:=frameReply{ms,size,w,h,q,first}
 if !clientProbeTimeout(v)&&(ms<0||first<0||first>ms){v.ms=0}
 n.mu.Lock();defer n.mu.Unlock()
 if ticket==0||ticket!=n.info.FrameTicket||n.frameResult==nil{return}
 select{case n.frameResult<-v:default:}
 n.info.FrameTicket=0
}
func(n *Node)frameSample(ctx context.Context,ch chan int,home string,pair bool)(frameReply,bool){
 return n.frameSampleWithin(ctx,ch,home,pair,fullFrameWait)
}
func(n *Node)frameSampleWithin(ctx context.Context,ch chan int,home string,pair bool,wait time.Duration)(frameReply,bool){
 v,ok,_:=n.frameSampleStatus(ctx,ch,home,pair,wait)
 return v,ok
}
// Distinguish expiration of our own trial window from a genuine client
// timeout (-1), invalid frame (0), path change or cancellation. A local
// deadline can be retried, but must never be a route latency sample.
func(n *Node)frameSampleStatus(ctx context.Context,ch chan int,home string,pair bool,wait time.Duration)(frameReply,bool,bool){
 n.mu.Lock()
 if ctx.Err()!=nil||n.lineCmd!=ch||!frameRoute(n.info,home,pair){n.mu.Unlock();return frameReply{},false,false}
 result:=make(chan frameReply,1)
 n.frameResult=result
 snapshot:=n.info
 n.frameSeq=n.frameSeq%1000000000+1
 n.info.FrameTicket=n.frameSeq
 n.mu.Unlock()
 defer func(){
  n.mu.Lock()
  if n.frameResult==result{n.info.FrameTicket=0;n.frameResult=nil}
  n.mu.Unlock()
 }()
 timer:=time.NewTimer(wait);defer timer.Stop()
 select{
 case <-ctx.Done():
 case <-timer.C:
  n.mu.Lock()
  expired:=ctx.Err()==nil&&n.lineCmd==ch&&frameRoute(n.info,home,pair)&&sameFramePath(snapshot,n.info)
  n.mu.Unlock()
  return frameReply{},false,expired
 case v:=<-result:
  n.mu.Lock();defer n.mu.Unlock()
  if ctx.Err()!=nil||n.lineCmd!=ch||!frameRoute(n.info,home,pair)||!sameFramePath(snapshot,n.info){return frameReply{},false,false}
  if clientProbeTimeout(v)&&snapshot.PeerHomeDERP!=""{return v,false,false}
  if v.ms<=0||v.size<=0{return frameReply{},false,false}
  return v,true,false
 }
 return frameReply{},false,false
}
func comparableFrame(a,b frameReply)bool{
 return sameFrameProfile(a,b)&&a.size>0&&b.size>0&&max(a.size,b.size)<=min(a.size,b.size)*5/4
}
func frameWins(old,next int)bool{return next>0&&next+25<=old&&next*10<=old*9}
// A route that crosses the full-frame submission target needs four comparable
// frames. The 25 ms/10% general switching margin can hide a stable
// 48 ms route behind a 55 ms one. Keep a small hysteresis at the
// boundary; this is a routing diagnostic, not physical-display proof.
func fastCrossing(old,next int)bool{
 return old>50&&next>0&&next<=50&&old-next>=4
}
// Prioritize a confirmed full-frame target above the weighted first-strip
// penalty. Once a target route is found, a faster first strip on a slower
// complete-frame route must not replace it. Outside that boundary retain
// the ordinary jitter/first-strip cost and conservative switch margin.
func betterMeasuredRoute(baseline,bestWorst,bestCost,nextWorst,nextCost int)bool{
 if nextWorst<=0||nextCost<=0{return false}
 if bestWorst<=50&&nextWorst>50{return false}
 if bestWorst>50&&fastCrossing(baseline,nextWorst){return true}
 return (frameWins(baseline,nextWorst)||fastCrossing(baseline,nextWorst))&&nextCost<bestCost
}
// A stalled baseline has no valid measured cost. Judge only confirmed
// recovery samples, never subtract a fictitious timeout latency. Prefer
// a target-level route over any fallback; otherwise favor full-frame
// worst time with a small margin for the weighted jitter/first-strip cost.
func betterRecoveredRoute(bestWorst,bestCost,nextWorst,nextCost int)bool{
 if nextWorst<=0||nextWorst>stalledRecoveryLimit||nextCost<=0{return false}
 if bestWorst==0{return true}
 if (bestWorst<=50)!=(nextWorst<=50){return nextWorst<=50}
 return nextWorst+4<=bestWorst||nextWorst<=bestWorst+3&&nextCost<bestCost
}
func pruneFrame(v frameReply,ceiling,bestWorst int)bool{
 // A first sample within the target still deserves the three subsequent
 // confirmation frames if the current winner is above 50 ms.
 return ceiling>0&&v.ms+v.first/3>=ceiling&&!(bestWorst>50&&v.ms<=50)
}
func betterLineRecord(old RelayLine,nextWorst,nextCost int)bool{
 if old.Cost==0{return true}
 // A single region can be tried in independent and paired modes. Keep
 // the confirmed fast full-frame mode in its row/history, even if the
 // other mode has a smaller weighted first-strip cost.
 if (old.FrameMS<=50)!=(nextWorst<=50){return nextWorst<=50}
 return nextCost<old.Cost
}
// For paired trials, wait for both reported homes where the remote
// status is known. Otherwise the app would score a mixed old/new
// path and attribute its result to the wrong region.
func frameRoute(info Info,code string,pair bool)bool{
 if info.PeerRelayed||info.Route!="Relay"||info.HomeDERP!=code{return false}
 return !pair||info.PairRegion==0||info.PeerHomeDERP==""||info.PeerHomeDERP==code
}

// A candidate is measured on the path actually reported at both ends. A
// home change during a frame invalidates that frame, rather than assigning
// old-route traffic to the new candidate.
func sameFramePath(a,b Info)bool{
 return a.HomeDERP==b.HomeDERP&&a.PeerHomeDERP==b.PeerHomeDERP&&a.PairRegion==b.PairRegion
}

type homeChoice struct{id int; paired bool}

func candidateRoute(info Info,code string,choice homeChoice,strict bool)bool{
 if !frameRoute(info,code,choice.paired){return false}
 if !strict{return true}
 if choice.paired{return info.PairRegion==choice.id&&info.PeerHomeDERP==code}
 return info.PairRegion==0&&info.PeerHomeDERP!=""
}

func(n *Node)stableHome(ctx context.Context,code string,choice homeChoice,strict bool,poll time.Duration)bool{
 if poll<=0{poll=400*time.Millisecond}
 ticks:=time.NewTicker(poll);defer ticks.Stop()
 limit:=time.NewTimer(8*time.Second);defer limit.Stop()
 matches:=0
 var previous Info
 for{
  select{
  case <-ctx.Done():return false
  case <-limit.C:return false
  case <-ticks.C:
   n.mu.Lock();info:=n.info;n.mu.Unlock()
   if info.Route=="Direct"||info.PeerRelayed{return false}
   if !sameFramePath(previous,info){matches=0;previous=info}
   if candidateRoute(info,code,choice,strict){matches++}else{matches=0}
   if matches>=5{return true}
  }
 }
}

func(n *Node)compareFrames(ctx context.Context,ch chan int,rows []RelayLine,home string,previous int,apply func(int)bool)string{
 return n.compareRoutes(ctx,ch,rows,home,previous,apply,len(rows))
}

// Compare full-frame client-submission times (not physical screen present).
// Penalize jitter as well as slow tails.
// A region that misses either complete frame cannot displace a measured winner.
func routeCost(a,b int)int{return max(a,b)+(max(a,b)-min(a,b))/2}
func measuredCost(a,b,x,y int)int{
 // Completion remains dominant. Penalize late and erratic first strips.
 return routeCost(a,b)+routeCost(x,y)/3
}
func(n *Node)compareRoutes(ctx context.Context,ch chan int,rows []RelayLine,home string,previous int,apply func(int)bool,limit int)string{
 return n.comparePathModes(ctx,ch,rows,home,homeChoice{previous,previous!=0},func(c homeChoice)bool{return apply(c.id)},limit,false)
}

// DERP routes to the receiver's home region. The large video return path
// and the small input request can therefore favor different regions. Test
// a controller-only preference as well as a shared regional preference;
// comparisons remain on the same authenticated encrypted desktop stream.
func(n *Node)comparePathModes(ctx context.Context,ch chan int,rows []RelayLine,home string,previous homeChoice,apply func(homeChoice)bool,limit int,variants bool)string{
 return n.comparePathModesPolicy(ctx,ch,rows,home,previous,apply,limit,variants,routeTrialPolicy{})
}
func(n *Node)comparePathModesPolicy(ctx context.Context,ch chan int,rows []RelayLine,home string,previous homeChoice,apply func(homeChoice)bool,limit int,variants bool,policy routeTrialPolicy)string{
 return n.comparePathOutcome(ctx,ch,rows,home,previous,apply,limit,variants,policy).notice
}
type routeCompareOutcome struct{notice string;target bool}
// Cancelled partial scans with a measured-but-still-slow winner should
// resume sooner. An already confirmed <=50 ms route keeps the ordinary
// cooldown. The target here is four full client-submission samples, never
// the physical-screen acceptance target.
func routeRetryDelay(result routeCompareOutcome,ended error,longPath bool)time.Duration{
 if !result.target{
  if ended==context.Canceled{return 20*time.Second}
  if ended==context.DeadlineExceeded{return 45*time.Second}
  if result.notice!="compared"&&result.notice!="recovered"&&(longPath||result.notice=="unsupported"||result.notice=="stalled"){return 45*time.Second}
 }
 return 4*time.Minute
}
// A slow asymmetric relay can otherwise spend its first trial pinning
// both devices to the distant controller region. Move one measured
// alternative ahead of it. The existing full-frame comparison still
// decides which path to retain, including after cancellation.
func prioritizeDetourTrial(rows []RelayLine, home, peer string, baseline int) {
 if baseline < 500 || asia(home) || asia(peer) || peer == "" || home == peer { return }
 best := -1
 for i, line := range rows {
  if line.ID <= 0 || line.ID > 999 || !pairable(line) || !asia(line.Code) || line.MS <= 0 || line.MS > 180 { continue }
  if best < 0 || line.MS < rows[best].MS { best = i }
 }
 if best > 0 {
  candidate := rows[best]
  copy(rows[1:best+1], rows[:best])
  rows[0] = candidate
 }
}

// When even the quicker first block consumes most of a long baseline,
// changing only the receiving region may leave input on a distant
// relay. Front-load at most two measured regional pairs. HTTPS only
// orders trials; it cannot confirm a new path. Preserve the remainder
// for the ordinary pass if neither shared route reaches the target.
func prioritizeLateFirst(rows []RelayLine,home,peer string,baseline,firstLow int)int{
 if home==""||peer==""||asia(home)||asia(peer)||firstLow<300||firstLow*4<baseline*3{return 0}
 placed:=0
 for placed<2{
  best:= -1
  for j:=placed;j<len(rows);j++{
   l:=rows[j]
   if !asia(l.Code)||l.ID<=0||l.ID>999||!pairable(l)||l.MS<=0||l.MS>180||l.MS*3>baseline{continue}
   if best<0||l.MS<rows[best].MS{best=j}
  }
  if best<0{break}
  candidate:=rows[best]
  copy(rows[placed+1:best+1],rows[placed:best])
  rows[placed]=candidate
  placed++
 }
 return placed
}

// If both endpoints are still on the same slow regional relay, the
// controller-only trial would leave the input path on that relay. Test
// one clearly nearer shared alternative first, even below 300 ms.
// A warm HTTPS round trip is a scheduling hint, never a frame result.
func regionalPairFirst(rows []RelayLine,home,peer string,baseline,firstLow int)int{
 if home!=peer||!asia(home)||baseline<80||firstLow*4<baseline*3{return 0}
 pick:=-1
 for i,l:=range rows{
  if l.Code==home||!asia(l.Code)||!pairable(l)||l.ID<=0||l.ID>999||l.MS<=0||l.MS>90||l.MS*4>baseline{continue}
  if pick<0||l.MS<rows[pick].MS{pick=i}
 }
 if pick<0{return 0}
 frontTrial(rows,pick)
 return 1
}

func frontTrial(rows []RelayLine,i int){
 l:=rows[i]
 copy(rows[1:i+1],rows[:i])
 rows[0]=l
}

// Recover the actual mode of a promising previous trial after regional
// hints reordered rows. The session worker has expired old entries.
// Do not copy old observations into the new score or count them toward
// the required two (or four) live confirmations.
func(h routeHistory)preferredTrial(rows []RelayLine,home,peer string,previous homeChoice,baseline,cost int)(int,homeChoice){
 if len(h)==0||baseline<=50||home==""||peer==""{return -1,homeChoice{}}
 best:=-1
 var top routeRecord
 for i,l:=range rows{
  r,ok:=h[l.Code]
  if !ok||r.id!=l.ID||l.ID<=0||l.ID==previous.id||l.Code==home||l.Code==peer||r.samples<2{continue}
  if r.paired&&(l.ID>999||!pairable(l)){continue}
  if r.worst<=50&&r.samples<4||!betterMeasuredRoute(baseline,baseline,cost,r.worst,r.cost){continue}
  if best<0||r.worst<=50&&top.worst>50||(r.worst<=50)==(top.worst<=50)&&r.cost<top.cost{
   best,top=i,r
  }
 }
 return best,homeChoice{top.id,top.paired}
}

func(n *Node)comparePathOutcome(ctx context.Context,ch chan int,rows []RelayLine,home string,previous homeChoice,apply func(homeChoice)bool,limit int,variants bool,policy routeTrialPolicy)routeCompareOutcome{
 var ref,stalledProfile frameReply
 baselineFirstLow:=0
 score:=func(code string,baseline,ceiling,bestWorst int,pair bool,wait time.Duration)(int,int,frameReply,bool){
  // An ordinary candidate needs two comparable samples (four at the
  // target). A stalled-baseline recovery always needs four complete
  // samples, with the same profile and comparable per-frame sizes.
  recovering:=clientProbeTimeout(stalledProfile)
  count:=2
  if recovering{count=4}
  localRef:=ref
  n.mu.Lock();snapshot:=n.info;n.mu.Unlock()
  var low,high,firstLow,firstHigh int
  for i:=0;i<count;i++{
   v,ok,expired:=n.frameSampleStatus(ctx,ch,code,pair,wait)
   n.mu.Lock();same:=sameFramePath(snapshot,n.info);n.mu.Unlock()
   if !same{return 0,0,frameReply{},false}
   if !ok{
    if clientProbeTimeout(v)&&(localRef.size==0||sameFrameProfile(localRef,v)){
     // Retain a partial *completed* baseline as byte-size evidence when
     // available. Never set a reference from an unconfirmed alternative.
     if !recovering{ref=localRef}
     return 0,0,v,false
    }
    return 0,0,frameReply{},expired
   }
   if recovering&&(!sameFrameProfile(stalledProfile,v)||v.ms>stalledRecoveryLimit){return 0,0,frameReply{},false}
   if localRef.size==0{localRef=v}
   if !comparableFrame(localRef,v){return 0,0,frameReply{},false}
   if i==0{
    if !policy.automatic&&!recovering&&pruneFrame(v,ceiling,bestWorst){return 0,0,frameReply{},false}
    low,firstLow=v.ms,v.first
   }
   low,high=min(low,v.ms),max(high,v.ms)
   firstLow,firstHigh=min(firstLow,v.first),max(firstHigh,v.first)
   if i==1&&high<=50{count=4}
   // Adding samples can only increase the worst full frame, worst
   // first strip and the two jitter ranges. If even this optimistic
   // score cannot pass the switch rules, there's no reason to send
   // another full frame during an idle scan. Never record a partial
   // trial as a measured route. Baseline and manual scans stay intact.
   if policy.automatic&&bestWorst>0&&i+1<count{
    optimistic:=measuredCost(low,high,firstLow,firstHigh)
    possible:=betterMeasuredRoute(baseline,bestWorst,ceiling,high,optimistic)
    if recovering{possible=betterRecoveredRoute(bestWorst,ceiling,high,optimistic)}
    if !possible{return 0,0,frameReply{},false}
   }
  }
  if !recovering&&baseline==0{baselineFirstLow=firstLow}
  ref=localRef
  cost:=measuredCost(low,high,firstLow,firstHigh)
  worst:=high
  for i:=range rows{if rows[i].Code==code&&(recovering&&betterRecoveredRoute(rows[i].FrameMS,rows[i].Cost,high,cost)||!recovering&&betterLineRecord(rows[i],high,cost)){
   rows[i].Cost=cost;rows[i].FirstMS=firstHigh
   rows[i].measuredPair=snapshot.PairRegion==rows[i].ID&&snapshot.PeerHomeDERP==code
   rows[i].FrameMS=high;rows[i].Jitter=high-low;rows[i].Samples=count
  }}
  n.mu.Lock()
  if n.lineCmd==ch{n.info.Lines=append([]RelayLine(nil),rows...)}
  n.mu.Unlock()
  return worst,cost,frameReply{},false
 }
 if home==""||len(rows)<2{return routeCompareOutcome{notice:"unsupported"}}
 n.mu.Lock()
 // The phone can already be on Hong Kong while the PC still uses
 // London. Compare the paired home against the original asymmetric path.
 canPair:=false
 for _,l:=range rows{if l.Code==home{canPair=pairable(l);break}}
 peerHome:=n.info.PeerHomeDERP
 if peerHome==""{peerHome=n.info.ProbeRegion}
 pairHome:=!previous.paired&&canPair&&peerHome!=""&&peerHome!=home
 n.mu.Unlock()
 if pairHome{
  for i,l:=range rows{if l.Code==home{
   copy(rows[1:i+1],rows[:i]);rows[0]=l;break
  }}
 }
 // Only a real, unchanged two-end client timeout unlocks recovery.
 // Other failures cannot identify a better route. A stalled baseline
 // has no latency value or comparable byte size unless a prior frame
 // completed; do not label a recovery as a measured improvement delta.
 baseline,best,timeout,_:=score(home,0,0,0,false,fullFrameWait)
 recovering:=baseline==0&&variants&&clientProbeTimeout(timeout)&&ctx.Err()==nil
 if baseline==0&&!recovering{return routeCompareOutcome{notice:"unsupported"}}
 if recovering{stalledProfile=timeout}
 // Four verified complete frames already meet the idle scan target.
 // Avoid disrupting that route with further provisional relay switches.
 if policy.automatic && baseline>0 && baseline<=50 {
  return routeCompareOutcome{notice:"unchanged",target:true}
 }
 var lead [2]int
 var twoEnds [2]int
 suggested:=func(id int)bool{return id>0&&(id==twoEnds[0]||id==twoEnds[1])}
 var remembered homeChoice
 if policy.automatic && variants {
  if pairHome{prioritizeDetourTrial(rows,home,peerHome,baseline)}
  count:=prioritizeLateFirst(rows,home,peerHome,baseline,baselineFirstLow)
  if count==0{count=regionalPairFirst(rows,home,peerHome,baseline,baselineFirstLow)}
  for i:=0;i<count;i++{lead[i]=rows[i].ID}
  // Only use a reply that arrived in parallel with the local scan
  // and baseline. No wait or delay for older peers. An actual prior
  // winner still gets first chance ahead of any HTTPS suggestion.
  plan:=twoEndPlan(rows,n.takeSurvey(ch),home,peerHome,pairHome,baseline,baselineFirstLow)
  twoEnds=promoteTwoEnds(rows,plan)
  if i,choice:=policy.history.preferredTrial(rows,home,peerHome,previous,baseline,best);i>=0{
   remembered=choice
   frontTrial(rows,i)
  }
 }
 bestWorst:=baseline
 winner,current,tried,valid:=previous,previous,0,0
 restoreNeeded:=false
 // Regions retain their distinct-candidate budget; an additional variant
 // is evaluated only while there is time and after a stable measured path.
 // Preserve a proven winner on cancellation or failure.
 type deferredTrial struct{index int;choice homeChoice}
 var timedLater []deferredTrial
 shortMiss:=make(map[int]bool)
 try:=func(index int,c homeChoice,markTried,firstPass bool)bool{
  l:=rows[index]
  n.mu.Lock()
  relay:=n.info.Route=="Relay"&&!n.info.PeerRelayed&&n.lineCmd==ch
  n.mu.Unlock()
  if !relay||ctx.Err()!=nil{return false}
  current=c
  switched:=apply(c)
  restoreNeeded=!switched
  if !switched||!n.stableHome(ctx,l.Code,c,variants,policy.settleTick){
   if markTried&&!shortMiss[index]&&ctx.Err()==nil{rows[index].tried=true}
   return false
  }
  ceiling:=0
  if policy.automatic||limit<len(rows)-1{ceiling=best}
  wait:=fullFrameWait
  if firstPass{
   wait=policy.candidateWait(bestWorst)
   if recovering&&bestWorst==0{wait=policy.candidateWait(stalledRecoveryLimit)}
  }
  ms,cost,_,expired:=score(l.Code,baseline,ceiling,bestWorst,c.paired,wait)
  if expired&&wait<fullFrameWait{
   shortMiss[index]=true
   timedLater=append(timedLater,deferredTrial{index,c})
  }
  if markTried&&!expired&&!shortMiss[index]&&ctx.Err()==nil{rows[index].tried=true}
  if ms>0{valid++}
  if recovering&&betterRecoveredRoute(bestWorst,best,ms,cost)||!recovering&&betterMeasuredRoute(baseline,bestWorst,best,ms,cost){best,bestWorst,winner=cost,ms,c}
  return ms>0
 }
 // On a long detour, test one promising shared relay early. Otherwise
 // every first-pass trial can keep sending input through the same slow
 // peer region. HTTPS times only order trials, never select a winner.
 var alternateModes []deferredTrial
 sharedTrialUsed:=false
 for index,l:=range rows{
  if ctx.Err()!=nil||tried>=limit{break}
  if l.Code==home&&!pairHome||l.ID==previous.id&&!pairHome{continue}
  n.mu.Lock()
  relay:=n.info.Route=="Relay"&&!n.info.PeerRelayed&&n.lineCmd==ch
  if relay{n.info.LineTried=tried+1}
  n.mu.Unlock()
  if !relay{break}
  tried++
  if variants&&l.Code!=home&&peerHome!=""&&l.Code!=peerHome{
   regional:=l.ID>0&&(l.ID==lead[0]||l.ID==lead[1]||suggested(l.ID))
   retry:=remembered.id>0&&l.ID==remembered.id
   sharedFirst:=regional||policy.automatic&&!sharedTrialUsed&&baseline>=500&&
    !asia(peerHome)&&asia(l.Code)&&pairable(l)&&l.ID>0&&l.ID<=999&&
    l.MS>0&&l.MS<=180
   if retry{sharedFirst=remembered.paired}
   if sharedFirst{sharedTrialUsed=true}
   choice:=homeChoice{l.ID,sharedFirst}
   try(index,choice,!policy.automatic,true)
   // score never accepts <=50 ms on fewer than four complete frames.
   // Keep the freshly confirmed mode without disrupting it again.
   if (regional||retry)&&winner==choice&&bestWorst>0&&bestWorst<=50{
    alternateModes=nil
    break
   }
   if policy.automatic{
    alternateModes=append(alternateModes,deferredTrial{index,homeChoice{l.ID,!sharedFirst}})
    continue
   }
  }
  try(index,homeChoice{l.ID,true},true,true)
  if suggested(l.ID)&&winner==(homeChoice{l.ID,true})&&bestWorst>0&&bestWorst<=50{
   alternateModes=nil
   break
  }
 }
 for _,trial:=range alternateModes{
  if ctx.Err()!=nil{break}
  try(trial.index,trial.choice,true,true)
 }
 // Give each distinct region a short first trial before allowing a
 // slow fallback to hold a full ticket window. A miss did not prove
 // that the route is bad. Return to these modes only if no complete
 // target-level winner exists and the original scan budget remains.
 for _,d:=range timedLater{
  if ctx.Err()!=nil||bestWorst>0&&bestWorst<=50{break}
  try(d.index,d.choice,false,false)
 }
 // A budget or an interaction should preserve completed wins. If
 // Tailscale has meanwhile established direct or UDP peer relay, undo
 // the temporary automatic DERP pin instead of restoring an old winner.
 n.mu.Lock();betterPath:=n.info.Route=="Direct"||n.info.PeerRelayed;n.mu.Unlock()
 if betterPath{winner=homeChoice{}}
 if (current!=winner||restoreNeeded)&&!apply(winner){return routeCompareOutcome{notice:"switch"}}
 target:=!betterPath&&bestWorst>0&&bestWorst<=50
 if recovering{
  if valid==0{return routeCompareOutcome{notice:"stalled"}}
  return routeCompareOutcome{"recovered",target}
 }
 if valid==0{return routeCompareOutcome{"unchanged",target}}
 return routeCompareOutcome{"compared",target}
}
// All three helpers run with n.mu held. The channel is the identity of
// this selected session, not merely a queue of pending commands. An old
// worker returning from a cancelled comparison must not overwrite the
// replacement session's newly reset cooldown or cancellation callback.
func(n *Node)lineSessionLocked(ctx context.Context,ch chan int)bool{
 return n.lineCmd==ch&&ctx.Err()==nil
}
func(n *Node)beginLineCommandLocked(ctx context.Context,ch chan int,cmd int,now time.Time)(int,bool){
 if !n.lineSessionLocked(ctx,ch){return 0,false}
 if cmd== -3{n.nextCompare=now.Add(4*time.Minute)}
 return n.info.ManualLine,true
}
func(n *Node)finishLineCompareLocked(ctx context.Context,ch chan int,cmd int,result routeCompareOutcome,ended error,longPath bool,now time.Time){
 if n.lineCmd!=ch{return}
 n.cancelCompare=nil
 if cmd== -3&&ctx.Err()==nil{n.nextCompare=now.Add(routeRetryDelay(result,ended,longPath))}
}
func(n *Node)lineWorker(ctx context.Context,ch chan int){
 n.lineLock.Lock()
 defer n.lineLock.Unlock()
 var lc *local.Client
 var err error
 history:=routeHistory{}
 var probeCache relayProbeCache
 pinned:=homeChoice{}
 var currentMap *tailcfg.DERPMap
 publishPair:=func(region int){
  if !allowedPair(currentMap,region){region=0}
  n.mu.Lock()
  if n.lineCmd==ch{n.info.PairRegion=region}
  n.mu.Unlock()
 }
 defer func(){
  if lc!=nil&&pinned.id!=0{preferLine(context.Background(),lc,0)}
  n.mu.Lock()
  if n.lineCmd==ch{n.clearSurveyLocked();n.lineCmd=nil;n.lineResetPending=false;n.info.PairRegion=0;n.info.LineBusy=false;n.info.Comparing=false;n.info.ManualLine=0;n.info.PreferredLine=0;n.info.FrameTicket=0}
  n.mu.Unlock()
 }()
 n.mu.Lock();current:=n.lineSessionLocked(ctx,ch);n.mu.Unlock()
 if !current{return}
 lc,err=n.server.LocalClient()
 apply:=func(c homeChoice)bool{
  id:=c.id
  if lc==nil||ctx.Err()!=nil{return false}
  n.mu.Lock();peerRelay:=n.info.PeerRelayed;n.mu.Unlock()
  if id!=0&&peerRelay{return false}
  // Changing only whether the host participates must not reset the
  // already established local home or NAT mapping a second time.
  if pinned.id!=id||id==0{
   if preferLine(ctx,lc,id)!=nil{
    if preferLine(context.Background(),lc,0)==nil{pinned=homeChoice{}}else{pinned=c}
    publishPair(0)
    return false
   }
  }
  if c.paired{publishPair(id)}else{publishPair(0)}
  pinned=c
  return true
 }
 for{
  var cmd int
  select{case <-ctx.Done():return;case cmd=<-ch:}
  n.mu.Lock()
  manual,current:=n.beginLineCommandLocked(ctx,ch,cmd,time.Now())
  n.mu.Unlock()
  if !current{return}
  notice:=""
  if err!=nil{lc,err=n.server.LocalClient()}
  if err!=nil{notice="map"}else if cmd==0||cmd== -4{
   history=routeHistory{}
   probeCache=relayProbeCache{}
   if !apply(homeChoice{}){notice="switch"}
   manual=0
  }else{
   limit,cancel:=context.WithTimeout(ctx,2500*time.Millisecond)
   dm,e:=lc.CurrentDERPMap(limit)
   cancel()
   currentMap=dm
   rows:=relayLines(dm)
   if e!=nil||len(rows)==0{notice="map"}else if cmd>0{
    notice="switch"
    for _,l:=range rows{if l.ID==cmd&&apply(homeChoice{cmd,true}){manual=cmd;notice="";break}}
    if pinned.id==0{manual=0}
   }else{
    publish:=func(){
     n.mu.Lock()
     if n.lineCmd==ch{n.info.Lines=append([]RelayLine(nil),rows...)}
     n.mu.Unlock()
    }
    publish()
    if cmd!= -1{
     n.mu.Lock()
     home:=n.info.HomeDERP
     n.mu.Unlock()
     // Probe the home and nearby public regions first, still include other regions.
     priority:=func(l RelayLine)int{
      if l.Code==home{return 0}
      if asia(home)&&asia(l.Code){return 1}
      return 2
     }
     sort.SliceStable(rows,func(i,j int)bool{return priority(rows[i])<priority(rows[j])})
     // On a long relay path let nearby regions enter the real frame
     // test promptly. Manual scans still cover the entire published map.
     scanBudget:=6500*time.Millisecond
     n.mu.Lock()
     detour:=n.info.PathMS>=300
     n.mu.Unlock()
     if cmd== -3&&detour{
      prioritizeForPath(rows,home,true)
      scanBudget=2400*time.Millisecond
     }
     if cmd != -3 || !probeCache.reuse(time.Now(), dm, rows) {
      if cmd== -3{
       n.mu.Lock()
       if ctx.Err()==nil{n.startSurveyLocked(ch)}
       n.mu.Unlock()
      }
      limit,cancel=context.WithTimeout(ctx,scanBudget)
      scanLines(limit,rows,measureEndpoint,publish)
      cancel()
      if ctx.Err() == nil {
       probeCache.remember(time.Now(), dm, rows)
      }
     }
     rankLines(rows)
     publish()
     if rows[0].MS<=0{notice="https"}
     n.mu.Lock()
     if n.lineCmd!=ch||ctx.Err()!=nil{n.mu.Unlock();return}
     n.nextCompare=time.Now().Add(4*time.Minute)
     if manual==0&&n.info.Route=="Relay"&&!n.info.PeerRelayed&&len(ch)==0&&(cmd== -2||time.Since(n.lastInput)>=3*time.Second){
      home=n.info.HomeDERP
      budget,count:=4*time.Minute,len(rows)
      peerHome:=n.info.PeerHomeDERP
      if peerHome==""{peerHome=n.info.ProbeRegion}
      if pinned.paired||home==peerHome||peerHome==""{count--}
      if cmd== -3{budget,count=100*time.Second,min(6,count)}
      n.info.LineTried,n.info.LineTotal=0,count
      cmp,stop:=context.WithTimeout(ctx,budget)
      n.cancelCompare=stop
      n.info.LineBusy=false;n.info.Comparing=true
      n.info.LineNotice=notice
      longPath:=detour||n.info.PathMS>=300
      n.mu.Unlock()
      prioritizeForPath(rows,home,longPath)
      history.order(rows,home,time.Now())
      result:=n.comparePathOutcome(cmp,ch,rows,home,pinned,apply,count,true,routeTrialPolicy{automatic:cmd== -3,history:history})
      notice=result.notice
      history.record(rows,time.Now())
      ended:=cmp.Err()
      stop()
      n.mu.Lock()
      n.finishLineCompareLocked(ctx,ch,cmd,result,ended,longPath,time.Now())
     }else if cmd== -3&&time.Since(n.lastInput)<3*time.Second{
      n.nextCompare=time.Now().Add(20*time.Second)
     }
     n.mu.Unlock()
    }
   }
  }
  n.mu.Lock()
  if n.lineCmd==ch{
   n.clearSurveyLocked()
   n.info.ManualLine=manual;n.info.PreferredLine=pinned.id
   n.info.Comparing=false;n.info.LineBusy=len(ch)>0
   if !n.info.LineBusy{n.info.LineNotice=notice;n.info.LineError=notice=="map"||notice=="switch"}
   if cmd== -4{n.lineResetPending=false;n.nextCompare=time.Time{};n.info.Lines=nil}
  }
  n.mu.Unlock()
 }
}
// Per connection only. Keep the strongest measured alternatives near the
// front and rotate unseen regions into the remaining slots. Never use old
// measurements to switch paths without another pair of comparable frames.
type routeRecord struct{
 cost,worst int
 at time.Time
 id,samples int
 paired bool
}
type routeHistory map[string]routeRecord
func(h routeHistory)order(rows []RelayLine,home string,now time.Time){
 for code,v:=range h{if now.Before(v.at)||now.Sub(v.at)>15*time.Minute{delete(h,code)}}
 if len(h)==0{return}
 var known,unseen,failed,active []RelayLine
 for _,l:=range rows{
  if l.Code==home{active=append(active,l);continue}
  old,ok:=h[l.Code]
  switch{
  case !ok:unseen=append(unseen,l)
  case old.cost==0:failed=append(failed,l)
  default:known=append(known,l)
  }
 }
 sort.SliceStable(known,func(i,j int)bool{
  a,b:=h[known[i].Code],h[known[j].Code]
  if (a.worst<=50)!=(b.worst<=50){return a.worst<=50}
  return a.cost<b.cost
 })
 // Interleave rather than repeatedly spending the full budget on the
 // same regions with good HTTPS but poor cross-carrier delivery.
 out:=rows[:0]
 for len(known)>0||len(unseen)>0{
  if len(known)>0{out=append(out,known[0]);known=known[1:]}
  if len(unseen)>0{out=append(out,unseen[0]);unseen=unseen[1:]}
 }
 out=append(out,failed...)
 copy(rows[len(out):],active)
}
func(h routeHistory)record(rows []RelayLine,now time.Time){
 for _,l:=range rows{
  if l.FrameMS>0{
   h[l.Code]=routeRecord{cost:max(l.Cost,l.FrameMS+l.Jitter/2),worst:l.FrameMS,at:now,id:l.ID,samples:l.Samples,paired:l.measuredPair}
  }else if l.tried{h[l.Code]=routeRecord{at:now,id:l.ID}}
 }
}
