package mesh

import (
 "context"
 "net"
 "net/netip"
 "time"

 "tailscale.com/ipn/ipnstate"
 "tailscale.com/tailcfg"
)

type pathPing func(context.Context,netip.Addr,tailcfg.PingType)(*ipnstate.PingResult,error)

type routeConn struct{
 net.Conn
 stop context.CancelFunc
}
func(c *routeConn)Close()error{c.stop();return c.Conn.Close()}
func(c *routeConn)CloseWrite()error{
 if half,ok:=c.Conn.(interface{CloseWrite()error});ok{return half.CloseWrite()}
 return nil
}

// Only called after verified() on the selected device. The mesh chooses
// the data path; the first ping reply is a sample, not an instruction to
// replace the stream or a guarantee that the data path is direct.
func(n *Node)startPath(parent context.Context,addr,id string,epoch uint64,ping pathPing)context.CancelFunc{
 ap,err:=netip.ParseAddrPort(addr)
 if err!=nil{return func(){}}
 dest,err:=target(ap.Addr())
 if err!=nil||dest!=addr{return func(){}}
 ctx,stop:=context.WithCancel(parent)
 n.mu.Lock()
 if parent.Err()!=nil||epoch!=n.epoch||id!=n.info.Selected{
  n.mu.Unlock();stop();return stop
 }
 if n.pathStop!=nil{n.pathStop()}
 n.pathStop=stop
 n.pathSeq++
 seq:=n.pathSeq
 wake:=make(chan struct{},1)
 n.pathWake=wake
 if n.server!=nil{
  n.info.FrameTicket=0;n.frameResult=nil;n.cancelCompare=nil;n.info.Comparing=false;n.info.LineNotice=""
  n.nextCompare=time.Time{}
  n.clearSurveyLocked()
  n.lineCmd=make(chan int,1)
  n.lineResetPending=false
  n.info.Lines=nil;n.info.PairRegion=0;n.info.ManualLine=0;n.info.PreferredLine=0
  n.info.LineBusy=false;n.info.LineError=false
  go n.lineWorker(ctx,n.lineCmd)
 }
 n.info.PathMS=0;n.info.ProbeRegion=""
 // Start rediscovering the authenticated selected peer’s usable NAT
 // endpoints while the TCP handshake is in flight, not after receiving
 // two slow relay replies. The shared guard prevents refresh storms.
 prewarm:=n.server!=nil&&n.info.Route!="Direct"&&!n.info.PeerRelayed
 n.mu.Unlock()
 if prewarm{go n.refreshNetwork(ctx)}
 go func(){
  defer func(){
   n.mu.Lock()
   if n.pathSeq==seq{n.pathStop=nil;n.pathWake=nil;n.info.PathMS=0;n.info.ProbeRegion=""}
   n.mu.Unlock()
  }()
  var health pathHealth
  var search directSearch
  var links linkSnapshot
  var mobileTick <-chan time.Time
  if mobileLinks!=nil{
   links.changed(mobileLinks())
   ticker:=time.NewTicker(time.Second)
   defer ticker.Stop()
   mobileTick=ticker.C
  }
  for ctx.Err()==nil{
   limit,cancel:=context.WithTimeout(ctx,2500*time.Millisecond)
   sample,e:=ping(limit,ap.Addr(),tailcfg.PingDisco)
   cancel()
   n.mu.Lock()
   if ctx.Err()!=nil||n.pathSeq!=seq||epoch!=n.epoch||n.info.Selected!=id{
    n.mu.Unlock();return
   }
   n.info.PathMS=0;n.info.ProbeRegion=""
   if e==nil&&sample!=nil&&sample.Err==""&&sample.LatencySeconds>0&&sample.LatencySeconds<=2.5{
    n.info.ProbeRegion=regionLabel(sample)
    n.info.PathMS=max(1,int(sample.LatencySeconds*1000+0.5))
   }

   n.mu.Unlock()
   wait,refresh:=health.observe(time.Now(),sample,e)
   wait,renew:=search.step(time.Now(),sample,e,wait)
   if refresh||renew{n.refreshLinks(ctx,search.fallBack)}
   // A recent endpoint refresh must not suppress actual route selection.
   if refresh{n.pathLine(ctx,seq,epoch,id,-3)}
   timer:=time.NewTimer(wait)
  waiting:
   for{
    select{
    case <-ctx.Done():timer.Stop();return
    case <-wake:timer.Stop();health.attempts=0;search.replies=0;break waiting
    case <-mobileTick:
     if !links.changed(mobileLinks()){continue}
     timer.Stop()
     health=pathHealth{}
     search=directSearch{}
     n.pathLine(ctx,seq,epoch,id,-4)
     n.refreshLinks(ctx,true)
     break waiting
    case <-timer.C:break waiting
    }
   }
  }
 }()
 return stop
}

// A network refresh can complete after the selected connection changes.
// Check ownership and queue the command together under the node lock.
func (n *Node) pathLine(ctx context.Context, seq, epoch uint64, id string, cmd int) bool {
 n.mu.Lock()
 defer n.mu.Unlock()
 if ctx.Err()!=nil || n.pathSeq!=seq || n.epoch!=epoch || n.info.Selected!=id {
  return false
 }
 return n.lineLocked(cmd)
}

func pathInterval(direct bool,attempts int)time.Duration{
 if direct{return 15*time.Second}
 return [...]time.Duration{time.Second,2*time.Second,5*time.Second,12*time.Second,20*time.Second}[min(attempts,4)]
}

// Only the single authenticated, active inbound session can start this
// worker. Resolve from the same-owner inventory, never from a wire address.
func(n *Node)reversePath(peer net.Conn,id string,slowAck <-chan struct{})context.CancelFunc{
 if n.server==nil||n.ctx==nil{return func(){}}
 ctx,cancel:=context.WithCancel(n.ctx)
 go func(){
  lc,err:=n.server.LocalClient()
  if err!=nil{return}
  defer func(){
   n.mu.Lock()
   if n.inboundPathPeer==peer{n.inboundPathPeer=nil;n.inboundPeerRelay=false;n.inboundDirect=false}
   n.mu.Unlock()
  }()
  var health pathHealth
  var search directSearch
  prewarm:=true
  for ctx.Err()==nil{
   n.mu.Lock()
   addr:=n.activeAddress(peer,id)
   n.mu.Unlock()
   if !addr.IsValid(){return}
   probe,stop:=context.WithTimeout(ctx,2500*time.Millisecond)
   result,e:=lc.Ping(probe,addr,tailcfg.PingDisco)
   stop()
   n.mu.Lock()
   valid:=n.activeAddress(peer,id)==addr
   if valid&&ctx.Err()==nil&&e==nil&&result!=nil&&result.Err==""&&result.LatencySeconds>0{
    n.inboundPathPeer=peer
    n.inboundDirect=directReply(result,e)
    n.inboundPeerRelay=result.PeerRelay!=""&&!n.inboundDirect
   }
   n.mu.Unlock()
   if !valid||ctx.Err()!=nil{return}
   // The host can begin its reciprocal STUN update on the first confirmed
   // relay reply, while the controlling peer is already probing the NAT.
   if prewarm&&e==nil&&result!=nil&&result.Err==""&&result.LatencySeconds>0{
    prewarm=false
    if result.DERPRegionID>0&&result.PeerRelay==""{go n.refreshNetwork(ctx)}
   }
   delay,refresh:=health.observe(time.Now(),result,e)
   delay,renew:=search.step(time.Now(),result,e,delay)
   if refresh||renew{n.refreshLinks(ctx,search.fallBack)}
   timer:=time.NewTimer(delay)
   select{
   case <-ctx.Done():timer.Stop();return
   case <-slowAck:timer.Stop();search.replies=0
   case <-timer.C:
   }
  }
 }()
 return cancel
}

// Caller holds n.mu. A revoked session or changed peer mapping ends probing.
func(n *Node)activeAddress(peer net.Conn,id string)netip.Addr{
 if id!=""&&n.active&&n.sessions[peer]==id&&n.allowed(id){
  for _,p:=range n.info.Peers{
   if p.ID!=id||p.Removed{continue}
   a,err:=netip.ParseAddr(p.IP)
   if err!=nil{continue}
   if _,err=target(a);err==nil{return a}
  }
 }
 return netip.Addr{}
}
