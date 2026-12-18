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
 n.info.PathMS=0
 n.mu.Unlock()
 go func(){
  defer func(){
   n.mu.Lock()
   if n.pathSeq==seq{n.pathStop=nil;n.info.PathMS=0}
   n.mu.Unlock()
  }()
  attempts:=0
  for ctx.Err()==nil{
   limit,cancel:=context.WithTimeout(ctx,2500*time.Millisecond)
   sample,e:=ping(limit,ap.Addr(),tailcfg.PingDisco)
   cancel()
   n.mu.Lock()
   if ctx.Err()!=nil||n.pathSeq!=seq||epoch!=n.epoch||n.info.Selected!=id{
    n.mu.Unlock();return
   }
   n.info.PathMS=0
   if e==nil&&sample!=nil&&sample.Err==""&&sample.LatencySeconds>0&&sample.LatencySeconds<=2.5{
    n.info.PathMS=max(1,int(sample.LatencySeconds*1000+0.5))
   }
   direct:=n.info.Route=="Direct"
   n.mu.Unlock()
   wait:=pathInterval(direct,attempts)
   if direct{attempts=0}else{attempts++}
   timer:=time.NewTimer(wait)
   select{case <-ctx.Done():timer.Stop();return;case <-timer.C:}
  }
 }()
 return stop
}
func pathInterval(direct bool,attempts int)time.Duration{
 if direct{return 15*time.Second}
 return [...]time.Duration{time.Second,2*time.Second,5*time.Second,12*time.Second,20*time.Second}[min(attempts,4)]
}

// Only the single authenticated, active inbound session can start this
// worker. Resolve from the same-owner inventory, never from a wire address.
func(n *Node)reversePath(peer net.Conn,id string)context.CancelFunc{
 if n.server==nil||n.ctx==nil{return func(){}}
 ctx,cancel:=context.WithCancel(n.ctx)
 go func(){
  lc,err:=n.server.LocalClient()
  if err!=nil{return}
  for attempt:=0;ctx.Err()==nil;attempt++{
   n.mu.Lock()
   addr:=n.activeAddress(peer,id)
   n.mu.Unlock()
   if !addr.IsValid(){return}
   probe,stop:=context.WithTimeout(ctx,2500*time.Millisecond)
   result,e:=lc.Ping(probe,addr,tailcfg.PingDisco)
   stop()
   direct:=e==nil&&result!=nil&&result.Err==""&&result.Endpoint!=""
   delay:=pathInterval(direct,attempt)
   if direct{attempt=-1}
   timer:=time.NewTimer(delay)
   select{case <-ctx.Done():timer.Stop();return;case <-timer.C:}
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
