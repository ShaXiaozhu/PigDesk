package mesh
import (
 "testing"
 "net"
 "tailscale.com/ipn/ipnstate"
 "tailscale.com/types/views"
)
func TestAccountBoundary(t *testing.T){
 a:=ipnstate.PeerStatus{ID:"a",UserID:1}
 b:=ipnstate.PeerStatus{ID:"b",UserID:1}
 if !owned(&a,&b){t.Fatal("same owner denied")}
 tag:=views.SliceOf([]string{"tag:shared"})
 for _,p:=range []*ipnstate.PeerStatus{nil,&a,{ID:"other",UserID:2},{ID:"anon"},{ID:"tag",Tags:&tag,UserID:1},{ID:"expired",UserID:1,Expired:true},{ID:"shared",UserID:1,ShareeNode:true},{ID:"alt",UserID:1,AltSharerUserID:2}}{
  if owned(&a,p)||owned(p,&a){t.Fatalf("unsafe owner match: %v",p)}
 }
}
func TestInboundIndependentOfSelection(t *testing.T){
 a,b:=net.Pipe();defer b.Close()
 n:=&Node{host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"first"},{ID:"other"}}},sessions:map[net.Conn]string{a:"first"}}
 if !n.Select("other")||!n.allowed("first")||!n.allowed("other"){t.Fatal("role collision")}
 n.SetHost(false)
 if n.info.Selected!="other"||len(n.sessions)!=0||n.allowed("first"){t.Fatal("pause did not close inbound independently")}
}
