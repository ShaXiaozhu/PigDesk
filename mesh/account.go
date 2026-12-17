package mesh

import (
 "context"
 "errors"
 "net"
 "time"
 "tailscale.com/ipn/ipnstate"
 "tailscale.com/client/local"
)

// An ACL-visible peer is not necessarily one of the user's own devices.
func owned(self,p *ipnstate.PeerStatus) bool {
 return self!=nil && p!=nil && self.ID!="" && p.ID!="" && p.ID!=self.ID &&
  self.UserID!=0 && p.UserID==self.UserID && !self.IsTagged() && !p.IsTagged() &&
  !self.Expired && !p.Expired && !p.ShareeNode && p.AltSharerUserID==0 && !self.ShareeNode && self.AltSharerUserID==0
}

func verified(ctx context.Context,lc *local.Client,addr,expected string)(string,error){
 deny:=errors.New("device ownership not verified")
 who,err:=lc.WhoIs(ctx,addr)
 if err!=nil || who==nil || who.Node==nil || who.Node.StableID=="" || len(who.Node.Tags)>0 {return "",deny}
 id:=string(who.Node.StableID)
 if expected!="" && id!=expected {return "",deny}
 st,err:=lc.Status(ctx)
 if err!=nil || st==nil || st.BackendState!="Running" {return "",deny}
 p:=st.Peer[who.Node.Key]
 if !owned(st.Self,p) || string(p.ID)!=id || p.UserID!=who.Node.User {return "",deny}
 return id,nil
}

func (n *Node) incoming(lc *local.Client) dialer {
 return func(ctx context.Context,c net.Conn)(net.Conn,error){
  id,err:=verified(ctx,lc,c.RemoteAddr().String(),"")
  if err!=nil{return nil,err}
  if !readRequest(c){return nil,errors.New("not a desktop request")}
  n.mu.Lock()
  authorized:=n.allowed(id)
  n.mu.Unlock()
  if !authorized {n.report("设备已移除或已暂停接收");return nil,errors.New("device no longer authorized")}
  dst,err:=localDesktop(ctx)
  if err!=nil{n.report("本机 21118 未返回桌面握手，请检查直接访问和安全软件记录");return nil,err}
  n.report("已收到本机桌面握手，正在转发")
  n.mu.Lock()
  if !n.allowed(id){n.mu.Unlock();dst.Close();return nil,errors.New("device no longer authorized")}
  if n.sessions==nil{n.sessions=map[net.Conn]string{}}
  n.sessions[c]=id
  n.mu.Unlock()
  return &session{Conn:dst,report:n.report,release:func(){n.mu.Lock();delete(n.sessions,c);n.mu.Unlock()}},nil
 }
}

func (n *Node) report(msg string){
 n.mu.Lock()
 n.info.LastDesktop=time.Now().Format("15:04:05")+" "+msg
 n.mu.Unlock()
}
type session struct{net.Conn; report func(string); release func()}
func (s *session) Close()error{s.release();return s.Conn.Close()}
func (s *session) CloseWrite()error{return s.Conn.(*greeted).Conn.(*net.TCPConn).CloseWrite()}

// Called with mu held.
func (n *Node) allowed(id string) bool{
 if !n.host || n.info.Signout!="" || n.info.State!="Running"{return false}
 for _,p:=range n.info.Peers{if p.ID==id && !p.Removed{return true}}
 return false
}
func (n *Node) prune(){
 for c,id:=range n.sessions{if !n.allowed(id){c.Close();delete(n.sessions,c)}}
}

func (n *Node) logout(){
 n.SetHost(false)
 n.Select("")
 lc,err:=n.server.LocalClient()
 if err==nil {
  ctx,cancel:=context.WithTimeout(n.ctx,8*time.Second)
  defer cancel()
  err=lc.Logout(ctx)
 }
 n.mu.Lock()
 defer n.mu.Unlock()
 if err!=nil {n.info.Signout="failed"}else{n.info.Signout="done"}
}
func(n *Node) Logout(){
 n.mu.Lock();defer n.mu.Unlock()
 if n.info.Signout=="pending"{return}
 n.info.Signout="pending"
 go n.logout()
}
