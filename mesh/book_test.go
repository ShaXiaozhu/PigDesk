package mesh
import("testing";"net";"context")
func TestBookIsolationAndRemoval(t *testing.T){
 d:=t.TempDir()
 ctx,stop:=context.WithCancel(context.Background());defer stop()
 a,b:=net.Pipe();defer b.Close()
 n:=&Node{dir:d,host:true,info:Info{Self:"me",State:"Running",Peers:[]Peer{{ID:"one",Name:"pc"},{ID:"two",Name:"pc"}}},sessions:map[net.Conn]string{a:"one"}}
 if !n.Edit(`{"Owner":"me","ID":"one","Op":"rename","Alias":"  宿舍电脑  "}`) || n.info.Peers[0].Alias!="宿舍电脑" || n.info.Peers[1].Alias!=""{t.Fatal("alias")}
 if !n.Select("one"){t.Fatal("select")}
 n.revoke=stop
 if n.Edit(`{"Owner":"other","ID":"one","Op":"remove"}`) || !n.Edit(`{"Owner":"me","ID":"one","Op":"remove"}`){t.Fatal("owner")}
 if ctx.Err()==nil || n.allowed("one") || n.Select("one") || len(n.sessions)!=0 || n.info.Selected!="" || !n.allowed("two"){t.Fatal("revoke")}
 records,err:=loadBook(d)
 if err!=nil || !records["me:one"].Removed || records["me:one"].Alias!="宿舍电脑" || records["other:one"].Removed{t.Fatal("persistence")}
 if !n.Edit(`{"Owner":"me","ID":"one","Op":"restore"}`)||!n.allowed("one")||n.info.Selected!=""{t.Fatal("restore")}
 if !n.Edit(`{"Owner":"me","ID":"one","Op":"rename","Alias":""}`)||n.info.Peers[0].Alias!=""{t.Fatal("reset")}
}
