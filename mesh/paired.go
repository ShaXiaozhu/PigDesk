package mesh

import(
 "context"
 "net"
 "time"
 "tailscale.com/tailcfg"
)

// The authenticated controller can suggest only a regional ID, never a
// hostname. Each host independently checks its own current network map.
func pairable(l RelayLine)bool{
 return l.managed||nearby(l.Code)||len(l.endpoints)>0
}
func allowedPair(dm *tailcfg.DERPMap,id int)bool{
 if id<=0||id>999{return false}
 for _,l:=range relayLines(dm){if l.ID==id&&pairable(l){return true}}
 return false
}

// Coalesce heartbeats without blocking mouse, keyboard or video.
func offerPair(ch chan int,id int){
 if ch==nil||id<0||id>999{return}
 select{case <-ch:default:}
 select{case ch<-id:default:}
}
func(n *Node)pairedSession(peer net.Conn,id string)(chan int,func()){
 if n.server==nil||n.ctx==nil{return nil,func(){}}
 ctx,stop:=context.WithCancel(n.ctx)
 ch:=make(chan int,1)
 done:=make(chan struct{})
 go func(){
  defer close(done)
  lc,e:=n.server.LocalClient()
  if e!=nil{return}
  pinned,target:=0,0
  var expires,retry time.Time
  release:=func(){
   if pinned==0{return}
   if preferLine(context.Background(),lc,0)!=nil{preferLine(context.Background(),lc,0)}
   pinned=0;n.lineLock.Unlock()
  }
  defer release()
  tick:=time.NewTicker(time.Second)
  defer tick.Stop()
  for{
   select{
   case <-ctx.Done():return
   case target=<-ch:expires=time.Now().Add(12*time.Second)
   case <-tick.C:
   }
   if ctx.Err()!=nil{return}
   n.mu.Lock()
   valid:=n.active&&n.sessions[peer]==id&&n.allowed(id)
   local:=n.lineCmd!=nil||n.inboundPathPeer==peer&&(n.inboundPeerRelay||n.inboundDirect)
   n.mu.Unlock()
   if !valid{return}
   if local||time.Now().After(expires){target=0}
   if target==pinned{continue}
   if target==0{release();continue}
   if time.Now().Before(retry){continue}
   retry=time.Now().Add(2*time.Second)
   limit,cancel:=context.WithTimeout(ctx,2*time.Second)
   dm,err:=lc.CurrentDERPMap(limit)
   cancel()
   if err!=nil||!allowedPair(dm,target){release();target=0;continue}
   if pinned==0&&!n.lineLock.TryLock(){continue}
   pinned=target
   if preferLine(ctx,lc,target)!=nil{release();target=0}
  }
 }()
 return ch,func(){stop();<-done}
}
