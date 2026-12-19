package mesh

import (
 "context"
 "time"

 "tailscale.com/ipn/ipnstate"
)

// One state machine per verified peer direction. Never equate missing
// replies with a direct path, or a single slow reply with persistent loss.
type pathHealth struct {
 attempts,slow int
 retryAfter time.Time
 backoff time.Duration
}

func directReply(r *ipnstate.PingResult,err error)bool{
 return err==nil&&r!=nil&&r.Err==""&&r.Endpoint!=""&&r.PeerRelay==""&&r.DERPRegionID==0
}

func(h *pathHealth)observe(now time.Time,r *ipnstate.PingResult,err error)(time.Duration,bool){
 if directReply(r,err){
  h.slow,h.attempts=0,0
  h.backoff=0
  return pathInterval(true,0),false
 }
 delay:=pathInterval(false,h.attempts)
 h.attempts=min(4,h.attempts+1)
 if err==nil&&r!=nil&&r.Err==""&&r.LatencySeconds>0&&r.LatencySeconds<0.35{
  h.slow=0
  h.backoff=0
  return delay,false
 }
 h.slow++
 if h.slow==1{return min(delay,2*time.Second),false}
 if now.Before(h.retryAfter){return min(delay,8*time.Second),false}
 // Ask the embedded node for a new endpoint/netcheck report. Keep
 // WireGuard and the active stream alive. Never pin a public relay.
 h.backoff=min(5*time.Minute,max(time.Minute,2*h.backoff))
 h.retryAfter=now.Add(h.backoff)
 h.attempts,h.slow=0,0
 return time.Second,true
}

// Shared cooldown also covers redials and concurrent inbound/outbound
// sessions. The optional API can fail without affecting the video stream.
func(n *Node)refreshNetwork(ctx context.Context){
 if n.server==nil||ctx.Err()!=nil{return}
 n.mu.Lock()
 if ctx.Err()!=nil||time.Now().Before(n.nextDiscovery){n.mu.Unlock();return}
 n.nextDiscovery=time.Now().Add(time.Minute)
 n.mu.Unlock()
 lc,err:=n.server.LocalClient()
 if err!=nil{return}
 limit,stop:=context.WithTimeout(ctx,time.Second)
 defer stop()
 _=lc.DebugAction(limit,"restun")
}

// Status transitions can interrupt a long direct-path sleep. Coalesce
// repeated status updates instead of continuously creating new workers.
func(n *Node)setRouteLocked(route string){
 if route==n.info.Route{return}
 before:=n.info.Route
 n.info.Route=route
 n.info.PathMS=0
 n.info.ProbeRegion=""
 if before=="Direct"&&route!="Direct"&&n.pathWake!=nil{
  select{case n.pathWake<-struct{}{}:default:}
 }
}

func regionLabel(r *ipnstate.PingResult)string{
 if r==nil||r.Err!=""||r.DERPRegionID<=0{return ""}
 s:=r.DERPRegionCode
 if len(s)<2||len(s)>12{return ""}
 for _,c:=range s{
  if !(c>='a'&&c<='z'||c>='A'&&c<='Z'||c>='0'&&c<='9'||c=='-'){return ""}
 }
 return s
}
