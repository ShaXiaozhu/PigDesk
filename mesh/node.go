package mesh

import (
 "context"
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

type Peer struct{ ID,Name,IP string; Online bool }
type Info struct{ Millis int64; Detail,Check,State,AuthURL,Self,Saved,Selected,Local,Route string; Peers []Peer }
type Node struct{
 host bool
 epoch uint64
 dialProbe func()error
 dir string
 saved bookmark
 mu sync.Mutex
 server *tsnet.Server
 info Info
 ctx context.Context
 stop context.CancelFunc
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
 name:="pigdesk-phone"
 if host{name="pigdesk-windows"}
 quiet:=func(string,...any){}
 s:=&tsnet.Server{Dir:dir,Hostname:name,UserLogf:quiet,Logf:quiet}
 ctx,stop:=context.WithCancel(context.Background())
 n:=&Node{host:host,dir:dir,saved:loadBookmark(dir),ctx:ctx,stop:stop,server:s,done:make(chan struct{}),info:Info{State:"Starting"}}
 go n.run()
 return n,nil
}
func (n *Node) Close(){n.stop();<-n.done}
func (n *Node) JSON()string{
 n.mu.Lock();defer n.mu.Unlock()
 data,_:=json.Marshal(n.info)
 return string(data)
}
func (n *Node) Select(id string)bool{
 n.mu.Lock();defer n.mu.Unlock()
 if id!=""{
  ok:=false
  for _,p:=range n.info.Peers{if p.ID==id{ok=true;break}}
  if !ok{return false}
 }
 if id!="" && n.info.Selected==id{return true}
 if id!="" && n.remember(id)!=nil{return false}
 if n.revoke!=nil{n.revoke();n.revoke=nil}
 n.epoch++;n.dialProbe=nil;n.info.Check=""
 n.info.Selected=id
 n.info.Local=""
 n.info.Route=""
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
  if p==nil||p.ID==""{continue}
  for _,ip:=range p.TailscaleIPs{
   dest,err:=target(ip);if err!=nil{continue}
   list=append(list,Peer{string(p.ID),p.HostName,ip.String(),p.Online})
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
 if n.revoke!=nil{n.revoke();n.revoke=nil}
 n.host=host;n.epoch++;n.dialProbe=nil
 n.info.Selected="";n.info.Check="";n.info.Local="";n.info.Route=""
}
func (n *Node) run(){
 defer close(n.done)
 s:=n.server
 if err:=s.Start();err!=nil{ n.startupError("Start failed",err);return }
 defer s.Close()
 lc,err:=s.LocalClient()
 if err!=nil{n.startupError("Local API failed",err);return}
 tick:=time.NewTicker(time.Second);defer tick.Stop()
 var current string
 var end func()
 var closed chan struct{}
 shutdown:=func(){if end!=nil{end();end=nil};closed=nil;current=""}
 defer shutdown()
 for {
  ctx,cancel:=context.WithTimeout(n.ctx,4*time.Second)
  st,err:=lc.Status(ctx)
  cancel()
  if err!=nil||st==nil{shutdown();n.fail("Status unavailable")}else{
   n.mu.Lock()
   host:=n.host
   generation:=n.epoch
   id:=n.info.Selected
   n.info.AuthURL=st.AuthURL
   n.info.State=st.BackendState
   self:=""
   if st.Self!=nil{self=string(st.Self.ID)}
   if self!=n.info.Self {id="";n.info.Selected="";n.info.Local=""}
   n.info.Self=self
   n.info.Saved=""
   if self!="" && self==n.saved.Owner{n.info.Saved=n.saved.Peer}
   list,addr,route:=peers(st,id)
   n.info.Peers=list
   n.info.Route=route
   n.mu.Unlock()
   key:=id+"/"+addr
   if host{key="host/"+key}
   if addr==""||st.BackendState!="Running"{key=""}
   if key!=current{
    shutdown()
    n.mu.Lock();n.info.Local="";n.dialProbe=nil;n.info.Check="";n.mu.Unlock()
    if key!=""{
     var l net.Listener
     var dial dialer
     if host{
      l,err=s.Listen("tcp",":"+port)
      dial=func(ctx context.Context,remote net.Conn)(net.Conn,error){
       identity,e:=lc.WhoIs(ctx,remote.RemoteAddr().String())
       if e!=nil||identity==nil||identity.Node==nil||string(identity.Node.StableID)!=id{return nil,errors.New("unauthorized device")}
       if !readRequest(remote){return nil,errors.New("no desktop request")}
       return (&net.Dialer{}).DialContext(ctx,"tcp4",desktop)
      }
     }else{
      l,err=net.Listen("tcp4","127.0.0.1:0")
      dial=func(ctx context.Context,caller net.Conn)(net.Conn,error){
       identity,e:=lc.WhoIs(ctx,addr)
       if e!=nil||identity==nil||identity.Node==nil||string(identity.Node.StableID)!=id{return nil,errors.New("device changed")}
       c,e:=s.Dial(ctx,"tcp",addr)
       if e!=nil{return nil,e}
       if caller!=nil {
        if e=preface(c,false);e!=nil{c.Close();return nil,e}
       }
       return c,nil
      }
     }
     if err!=nil{n.fail("Listen failed")}else{
      current=key
      life,stop:=context.WithCancel(n.ctx)
      ch:=make(chan struct{})
      closed=ch
      end=func(){stop();<-ch}
      go func(){defer close(ch);_ = serve(life,l,dial)}()
      n.mu.Lock()
      if n.info.Selected==id && n.host==host && generation==n.epoch{n.info.Local=l.Addr().String();n.revoke=stop;if !host{n.dialProbe=probeFunc(life,dial)}}else{stop()}
      n.mu.Unlock()
     }
    }
   }
  }
  select{case <-n.ctx.Done():return;case <-tick.C:case <-closed:shutdown();n.mu.Lock();n.info.Local="";n.epoch++;n.dialProbe=nil;n.info.Check="";n.mu.Unlock()}
 }
}
