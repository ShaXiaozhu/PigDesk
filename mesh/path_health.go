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
func(n *Node)refreshNetwork(ctx context.Context)bool{return n.refreshLinks(ctx,false)}

// A change in the local interface snapshot invalidates the old mapping.
// Keep a separate short guard for address churn. Ordinary relay traffic
// cannot trigger this exception to the one-minute discovery cooldown.
func(n *Node)reserveDiscovery(now time.Time,handoff bool)bool{
 if handoff{
  if now.Before(n.nextHandoff){return false}
  n.nextHandoff=now.Add(5*time.Second)
 }else if now.Before(n.nextDiscovery){return false}
 n.nextDiscovery=now.Add(time.Minute)
 return true
}
func(n *Node)refreshLinks(ctx context.Context,handoff bool)bool{
 if n.server==nil||ctx.Err()!=nil{return false}
 n.mu.Lock()
 if ctx.Err()!=nil||!n.reserveDiscovery(time.Now(),handoff){n.mu.Unlock();return false}
 n.mu.Unlock()
 lc,err:=n.server.LocalClient()
 if err!=nil{return false}
 limit,stop:=context.WithTimeout(ctx,time.Second)
 defer stop()
 return lc.DebugAction(limit,"restun")==nil
}

// Status transitions can interrupt a long direct-path sleep. Coalesce
// repeated status updates instead of continuously creating new workers.
func(n *Node)setRouteLocked(route string){
 if route==n.info.Route{return}
 before:=n.info.Route
 n.info.Route=route
 n.info.PathMS=0
 n.info.ProbeRegion=""
 if route=="Direct"&&n.cancelCompare!=nil{n.cancelCompare()}
 if before=="Direct"&&route!="Direct"{n.nextCompare=time.Time{}}
 if before=="Direct"||route=="Direct"{
  if n.pathWake!=nil{select{case n.pathWake<-struct{}{}:default:}}
 }
}

// An automatic preference is provisional. Once a direct route has
// recovered, keeping its DERP pin would force a stale fallback on the
// next handoff and may keep the other endpoint's home pinned as well.
func(n *Node)releaseDirectPreferenceLocked()bool{
 return n.info.Route=="Direct"&&n.info.ManualLine==0&&(n.info.PreferredLine!=0||n.info.PairRegion!=0||n.info.Comparing)
}

// Caller holds n.mu. Do not let an automatic DERP pin survive a
// verified peer-relayed route or continue to compare DERP frames on it.
func(n *Node)setPeerRouteLocked(home string,active bool)bool{
 switched:=active!=n.info.PeerRelayed
 n.info.PeerHomeDERP=home
 n.info.PeerRelayed=active
 if switched{
  n.nextCompare=time.Time{}
  n.info.PathMS=0;n.info.ProbeRegion=""
  if n.pathWake!=nil{select{case n.pathWake<-struct{}{}:default:}}
  if n.cancelCompare!=nil{n.cancelCompare()}
 }
 return active&&n.info.ManualLine==0&&(n.info.PreferredLine!=0||n.info.PairRegion!=0||n.info.Comparing)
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

// A slow video ACK can include encoding and queueing. It only wakes
// discovery, and is never itself counted as a failed network probe.
type pathAlert struct{
 wake chan struct{}
 next time.Time
}
func(a *pathAlert)observe(sent,ack time.Time){
 if ack.Sub(sent)<900*time.Millisecond||ack.Before(a.next){return}
 a.next=ack.Add(12*time.Second)
 select{case a.wake<-struct{}{}:default:}
}

// Android supplies an app-visible interface snapshot while connected.
// Keep addresses in memory only, never in status, release logs or telemetry.
var mobileLinks func()map[string]bool

type linkSnapshot struct{
 previous map[string]bool
}
func(s *linkSnapshot)changed(current map[string]bool)bool{
 if current==nil{return false} // an enumeration error is not a handoff
 old:=s.previous
 s.previous=current
 if old==nil||len(current)==0{return false}
 if len(old)!=len(current){return true}
 for key:=range current{if !old[key]{return true}}
 return false
}

// Both authenticated ends use a short discovery burst while the live
// stream stays on its working route. A low relay RTT does not prove that
// the NAT endpoint list is current. Refresh it once on two relay replies.
type directSearch struct{
 replies,costlyDERP int
 after,retrial time.Time
 retrialBackoff time.Duration
 wasDirect,fallBack bool
}
func(d *directSearch)step(now time.Time,p *ipnstate.PingResult,e error,wait time.Duration)(time.Duration,bool){
 d.fallBack=false
 if directReply(p,e){
  d.replies,d.costlyDERP=0,0
  d.retrial=time.Time{};d.retrialBackoff=0
  d.wasDirect=true
  return wait,false
 }
 // A successful non-direct reply after a direct session implies that
 // the old mapping may be invalid. A timeout alone cannot establish it.
 if e!=nil||p==nil||p.Err!=""||(p.DERPRegionID==0&&p.PeerRelay=="")||p.LatencySeconds<=0{
  d.costlyDERP=0
  return wait,false
 }
 if d.wasDirect{
  d.wasDirect=false
  d.fallBack=true
  d.replies=0
 }
 d.replies=min(5,d.replies+1)
 refresh:=d.fallBack||d.replies==2&&!now.Before(d.after)
 // A medium-latency but steady DERP path otherwise never gets another
 // discovery burst: replies saturates at five and pathHealth treats
 // successful <350ms pings as healthy. NAT mappings can change while
 // this authenticated session remains active. Use only two successive
 // >50ms successful DERP replies as eligibility for periodic discovery;
 // this is RTT, NOT an input-to-visible-frame latency measurement.
 // Keep the existing slow/failure recovery in pathHealth, and do not
 // periodically disturb a healthy DERP or an existing UDP peer relay.
 costly:=p.DERPRegionID>0&&p.PeerRelay==""&&p.LatencySeconds>.05&&p.LatencySeconds<.35
 if costly{d.costlyDERP=min(2,d.costlyDERP+1)}else{d.costlyDERP=0}
 if costly&&d.costlyDERP>=2{
  periodic:=!d.retrial.IsZero()&&!now.Before(d.retrial)&&!now.Before(d.after)
  if periodic{
   refresh=true
   d.replies=1
   d.retrialBackoff=min(5*time.Minute,max(2*time.Minute,d.retrialBackoff*2))
  }
  if d.retrial.IsZero()||refresh{
   d.retrialBackoff=max(2*time.Minute,d.retrialBackoff)
   d.retrial=now.Add(d.retrialBackoff)
  }
 }
 // reserveDiscovery still owns the shared one-minute guard across both
 // session directions. Retain our bounded exponential delay even if
 // another worker already took the refresh slot.
 if refresh{d.after=now.Add(time.Minute)}
 switch d.replies{
 case 1:wait=min(wait,300*time.Millisecond)
 case 2:wait=min(wait,650*time.Millisecond)
 case 3:wait=min(wait,1500*time.Millisecond)
 case 4:wait=min(wait,4*time.Second)
 }
 return wait,refresh
}
