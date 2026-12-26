package mesh

import (
 "context"
 "crypto/rand"
 "encoding/base64"
 "encoding/json"
 "errors"
 "net"
 "os"
 "path/filepath"
 "sort"
 "regexp"
 "runtime"
 "strings"
 "sync"
 "time"

 "tailscale.com/ipn/ipnstate"
 "tailscale.com/tsnet"
)

type Peer struct{ ID,Name,IP,OS string; Online bool; Alias string; Removed bool }
type Info struct{ PairRegion,RouteSurvey int; LineTried,LineTotal int; Comparing bool; FrameTicket int; LineNotice string; HomeDERP,PeerHomeDERP string; PeerRelayed bool; Lines []RelayLine; ManualLine,PreferredLine int; LineBusy,LineError bool; ProbeRegion string; PathMS int; Channel,Pending int; AllowSound, Protected, Controlling, NeedsPassword bool; Ticket string;  LastDesktop,Signout,Account,Inbound string; Millis int64; Detail,Check,State,AuthURL,Self,Saved,Selected,Local,Route string; Peers []Peer }
type Node struct{
 configured bool
 pass []byte
 active bool
 serial int
 inbox,outbox [][]byte
 nextAttempt time.Time
 stopInbound context.CancelFunc
 sessions map[net.Conn]string
 host bool
 epoch uint64
 dialProbe func()error
 dir string
 book book
 saved bookmark
 mu sync.Mutex
 server *tsnet.Server
 info Info
 ctx context.Context
 stop context.CancelFunc
 pathStop context.CancelFunc
 frameSeq int
 frameResult chan frameReply
 cancelCompare context.CancelFunc
 lastInput time.Time
 nextCompare,nextSurvey time.Time
 surveySeq int
 surveyHints map[int]int
 lineLock sync.Mutex
 lineCmd chan int
 lineResetPending bool
 pathSeq uint64
 pathWake chan struct{}
 nextDiscovery,nextHandoff time.Time
 inboundPathPeer net.Conn
 inboundPeerRelay,inboundDirect bool
 selectionChanged chan struct{}
 done chan struct{}
 revoke context.CancelFunc
}

func New(dir string,host bool)(*Node,error){
 if !filepath.IsAbs(dir){return nil,errors.New("private state path required")}
 if err:=os.MkdirAll(dir,0700);err!=nil{return nil,err}
 // tsnet.Dir does not cover logpolicy.LogsDir. Android apps have no
 // writable global home and logpolicy panics without a safe directory.
 if runtime.GOOS=="android" {
  if err:=os.Setenv("TS_LOGS_DIR",dir);err!=nil{return nil,err}
 }
 records,err:=loadBook(dir);if err!=nil{return nil,err}
 name:="pigdesk-phone"
 if host{
  name="pigdesk-windows"
  if hostname,e:=os.Hostname();e==nil && hostname!="" {name="pigdesk-"+hostname}
 }
 quiet:=func(string,...any){}
 s:=&tsnet.Server{Dir:dir,Hostname:name,UserLogf:quiet,Logf:quiet}
 ctx,stop:=context.WithCancel(context.Background())
 n:=&Node{selectionChanged:make(chan struct{},1),book:records,host:host,dir:dir,saved:loadBookmark(dir),ctx:ctx,stop:stop,server:s,done:make(chan struct{}),info:Info{State:"Starting"}}
 go n.run()
 return n,nil
}
func (n *Node) Close(){n.stop();<-n.done}
func (n *Node) JSON()string{
 n.mu.Lock();defer n.mu.Unlock()
 n.info.Protected=len(n.pass)==48; n.info.Controlling=n.active; data,_:=json.Marshal(n.info)
 return string(data)
}
func (n *Node) Select(id string)bool{
 n.mu.Lock();defer n.mu.Unlock()
 if id!=""{
  ok:=false
  for _,p:=range n.info.Peers{if p.ID==id && !p.Removed{ok=true;break}}
  if !ok{return false}
 }
 if id!="" && n.info.Selected==id{return true}
 if id!="" && n.remember(id)!=nil{return false}
 if n.revoke!=nil{n.revoke();n.revoke=nil}
 n.epoch++;n.dialProbe=nil;n.info.Check=""
 n.info.PathMS=0;n.info.ProbeRegion=""
 n.info.Selected=id
 n.info.Local=""
 n.info.Route=""; n.info.PeerRelayed=false; n.info.PeerHomeDERP=""
 select{case n.selectionChanged<-struct{}{}:default:}
 if id=="" {return n.remember("")==nil}
 return true
}
func (n *Node) fail(msg string){
 n.mu.Lock();defer n.mu.Unlock()
 n.info=Info{State:msg}
}
func peers(st *ipnstate.Status,selected string)([]Peer,string,string){
 var list []Peer
 addr,route:="",""
 for _,p:=range st.Peer {
  if !owned(st.Self,p){continue}
  for _,ip:=range p.TailscaleIPs{
   dest,err:=target(ip);if err!=nil{continue}
   list=append(list,Peer{ID:string(p.ID),Name:p.HostName,IP:ip.String(),OS:p.OS,Online:p.Online})
   if string(p.ID)==selected{
    addr=dest
    switch {case p.CurAddr!="":route="Direct";case p.Active && (p.Relay!=""||p.PeerRelay!=""):route="Relay";default:route="Unknown"}
   }
   break
  }
 }
 sort.Slice(list,func(i,j int)bool{return list[i].ID<list[j].ID})
 return list,addr,route
}
// Only expose route metadata for the same verified-owner inventory.
func peerRouteInfo(st *ipnstate.Status,id string)(string,bool){
 if id==""{return "",false}
 for _,p:=range st.Peer{
  if string(p.ID)==id&&owned(st.Self,p){
   return p.Relay,p.Active&&p.CurAddr==""&&p.PeerRelay!=""
  }
 }
 return "",false
}
func (n *Node) startupError(stage string, err error) {
 detail:=strings.ReplaceAll(err.Error(),n.dir,"<private>")
 detail=regexp.MustCompile(`(?i)(https?://|tskey-|nodekey:|privkey:|mkey:|machinekey:)[^[:space:]]+`).ReplaceAllString(detail,"<hidden>")
 if len(detail)>300 {detail=detail[:300]}
 n.mu.Lock();defer n.mu.Unlock()
 n.info=Info{State:stage,Detail:detail}
}
func (n *Node) SetHost(host bool){
 n.mu.Lock();defer n.mu.Unlock()
 if n.host==host{return}
 n.host=host
 n.prune()
 if !host && n.stopInbound!=nil {n.stopInbound();n.stopInbound=nil}
 n.info.Inbound=""
}
func (n *Node) run(){
 defer close(n.done)
 s:=n.server
 if err:=s.Start();err!=nil{ n.startupError("Start failed",err);return }
 defer s.Close()
 lc,err:=s.LocalClient()
 if err!=nil{n.startupError("Local API failed",err);return}
 tick:=time.NewTicker(time.Second);defer tick.Stop()
 var receiving string
 var inboundDone chan struct{}
 stopInbound:=func(){
  n.mu.Lock()
  if n.stopInbound!=nil{n.stopInbound();n.stopInbound=nil}
  n.info.Inbound=""
  n.mu.Unlock()
  if inboundDone!=nil{<-inboundDone;inboundDone=nil}
  receiving=""
 }
 defer stopInbound()
 var current string
 var end func()
 var closed chan struct{}
 shutdown:=func(){if end!=nil{end();end=nil};closed=nil;current=""}
 defer shutdown()
 for {
  ctx,cancel:=context.WithTimeout(n.ctx,4*time.Second)
  st,err:=lc.Status(ctx)
  cancel()
  if err!=nil||st==nil{shutdown();stopInbound();n.fail("Status unavailable")}else{
   n.mu.Lock()
   host:=n.host
   generation:=n.epoch
   id:=n.info.Selected
   n.info.AuthURL=st.AuthURL
   n.info.State=st.BackendState
   self:=""
   n.info.HomeDERP=""
   if st.Self!=nil{self=string(st.Self.ID);n.info.HomeDERP=st.Self.Relay}
   if self!=n.info.Self {id="";n.info.Selected="";n.info.Local=""}
   n.info.Self=self
   n.info.Account=""
   if st.Self!=nil {n.info.Account=st.User[st.Self.UserID].LoginName}
   enabled:=host && n.configured && st.BackendState=="Running" && self!="" && st.Self.UserID!=0 && !st.Self.Expired && !st.Self.IsTagged() && n.info.Signout==""
   if n.stopInbound==nil && receiving!="" {receiving="stopping"}
   n.info.Saved=""
   if self!="" && self==n.saved.Owner{n.info.Saved=n.saved.Peer}
   list,addr,route:=peers(st,id)
   n.decorate(list)
   n.info.Peers=list
   n.prune()
   if id!="" && addr=="" {n.info.Selected="";id=""}
   n.setRouteLocked(route)
   // The selected peer's reported home is useful while changing paired
   // DERP preferences. PeerRelay describes an existing authenticated
   // UDP relay, independent of the peer's DERP registration.
   peerHome,peerRelayed:=peerRouteInfo(st,id)
   resetPref:=n.setPeerRouteLocked(peerHome,peerRelayed)||n.releaseDirectPreferenceLocked()
   if resetPref{n.lineLocked(-4)}
   n.mu.Unlock()
   if !enabled || receiving!=self { stopInbound() }
   if enabled && receiving=="" {
    listener,e:=s.Listen("tcp",":"+port)
    n.mu.Lock()
    if e!=nil {n.info.Inbound="error"} else if !n.host {listener.Close()} else {
     life,stop:=context.WithCancel(n.ctx)
     n.stopInbound=stop
     done:=make(chan struct{})
     inboundDone=done
     receiving=self
     n.info.Inbound="ready"
     go func(){defer close(done);_=serve(life,listener,n.incoming(lc))}()
    }
    n.mu.Unlock()
   }
   key:=self+"/"+id+"/"+addr
   if addr==""||st.BackendState!="Running"{key=""}
   if key!=current{
    shutdown()
    n.mu.Lock();n.info.Local="";n.dialProbe=nil;n.info.Check="";n.mu.Unlock()
    if key!=""{
     var l net.Listener
     var dial dialer
     var slot reservation
     life,stop:=context.WithCancel(n.ctx)
     var ticket [32]byte
     rand.Read(ticket[:])
     {
      l,err=net.Listen("tcp4","127.0.0.1:0")
      dial=func(ctx context.Context,caller net.Conn)(net.Conn,error){
       if caller!=nil && !localAccess(caller,ticket){return nil,errors.New("invalid local ticket")}
       if _,e:=verified(ctx,lc,addr,id);e!=nil{return nil,e}
       if caller!=nil {
        if prepared:=slot.take();prepared!=nil{return prepared,nil}
       }
       stopPath:=n.startPath(life,addr,id,generation,lc.Ping)
       c,e:=s.Dial(ctx,"tcp",addr)
       if e!=nil{stopPath();return nil,e}
       c=&routeConn{Conn:c,stop:stopPath}
       if caller!=nil {
        if e=preface(c,false);e!=nil{c.Close();return nil,e}
       }
       return c,nil
      }
     }
     if err!=nil{stop();n.fail("Listen failed")}else{
      current=key
      ch:=make(chan struct{})
      closed=ch
      end=func(){stop();slot.discard();<-ch}
      go func(){defer close(ch);_ = serve(life,l,dial)}()
      n.mu.Lock()
      if n.info.Selected==id && generation==n.epoch{n.info.Local=l.Addr().String();n.info.Ticket=base64.StdEncoding.EncodeToString(ticket[:]);n.revoke=stop
       n.dialProbe=func()error{
        if e:=slot.prepare(life,dial);e!=nil{return e}
        need:=slot.needsPassword()
        n.mu.Lock()
        if generation==n.epoch {n.info.NeedsPassword=need}
        n.mu.Unlock()
        return nil
       }
      }else{stop()}
      n.mu.Unlock()
     }
    }
   }
  }
  select{case <-n.ctx.Done():return;case <-tick.C:case <-n.selectionChanged:case <-inboundDone:stopInbound();case <-closed:shutdown();n.mu.Lock();n.info.Local="";n.epoch++;n.dialProbe=nil;n.info.Check="";n.mu.Unlock()}
 }
}
