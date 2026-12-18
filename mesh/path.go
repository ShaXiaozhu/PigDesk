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
