package mesh
import("context";"io";"net";"net/netip";"testing";"time";"bytes")
func TestTarget(t *testing.T){
 for _,ip:=range []string{"127.0.0.1","::1","100.100.100.100","192.168.1.2","100.128.0.1"}{
  if _,err:=target(netip.MustParseAddr(ip));err==nil{t.Fatal(ip)}
 }
 if dst,_:=target(netip.MustParseAddr("100.66.1.2"));dst!="100.66.1.2:32118"{t.Fatal(dst)}
}
func TestTransferAndRevoke(t *testing.T){
 l,err:=net.Listen("tcp4","127.0.0.1:0");if err!=nil{t.Fatal(err)}
 ctx,stop:=context.WithCancel(context.Background());defer stop()
 a,b:=net.Pipe();defer b.Close()
 done:=make(chan error,1)
 go func(){done<-serve(ctx,l,func(context.Context,net.Conn)(net.Conn,error){return a,nil})}()
 c,err:=net.Dial("tcp4",l.Addr().String());if err!=nil{t.Fatal(err)};defer c.Close()
 deadline:=time.Now().Add(4*time.Second)
 c.SetDeadline(deadline);b.SetDeadline(deadline)
 send:=func(from,to net.Conn,data []byte){
  go from.Write(data)
  buf:=make([]byte,len(data))
  if _,err:=io.ReadFull(to,buf);err!=nil||!bytes.Equal(data,buf){t.Fatal("corrupt transfer",err)}
 }
 send(c,b,[]byte("tap"));send(b,c,bytes.Repeat([]byte("frame"),200000))
 stop()
 select{case <-done:case <-time.After(time.Second):t.Fatal("session still active")}
 if _,err:=c.Read(make([]byte,1));err!=io.EOF{t.Fatal(err)}
}
func TestSelection(t *testing.T){
 n:=&Node{info:Info{Peers:[]Peer{{ID:"known"}}}}
 if n.Select("unknown")||!n.Select("known")||!n.Select("")||n.info.Selected!=""{t.Fatal("bad selection")}
}
func TestRevokeImmediately(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background())
 defer cancel()
 n:=&Node{info:Info{Selected:"known",Local:"127.0.0.1:1"},revoke:cancel}
 if !n.Select("")||n.info.Local!=""||ctx.Err()==nil{t.Fatal("revoke did not close active route")}
}
func TestFavoriteIsNotAuthorization(t *testing.T) {
    dir := t.TempDir()
    n := &Node{dir:dir, info:Info{Self:"phone", Peers:[]Peer{{ID:"pc"}}}}
    if !n.Select("pc") { t.Fatal("save failed") }
    restored := &Node{dir:dir, saved:loadBookmark(dir)}
    if restored.saved != (bookmark{Owner:"phone", Peer:"pc"}) || restored.info.Selected != "" {
        t.Fatal("bookmark must not start a listener")
    }
    if !restored.Select("") || loadBookmark(dir).Peer != "" { t.Fatal("forget failed") }
}
func TestProtocol(t *testing.T){
    for _,probe:=range []bool{true,false}{
        a,b:=net.Pipe()
        result:=make(chan bool,1)
        go func(){result<-readRequest(b);b.Close()}()
        if err:=preface(a,probe);err!=nil{t.Fatal(err)}
        a.Close()
        if <-result==probe{t.Fatal("wrong desktop decision")}
    }
    a,b:=net.Pipe()
    go func(){a.Write([]byte("NOPE"));a.Close()}()
    if readRequest(b){t.Fatal("unknown request accepted")}
    b.Close()
}

func TestRoleChangeRevokes(t *testing.T) {
 ctx,cancel:=context.WithCancel(context.Background())
 defer cancel()
 n:=&Node{host:true,revoke:cancel,info:Info{Selected:"phone",Local:"listener",Check:"Ready"}}
 n.SetHost(false)
 if ctx.Err()==nil||n.host||n.info.Selected!=""||n.info.Local!=""||n.info.Check!=""{t.Fatal("role change retained authority")}
}
