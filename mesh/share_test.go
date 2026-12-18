package mesh
import("net";"testing";"time";"io";"bytes")
func TestRejectWrongPassword(t *testing.T){
 a,b:=net.Pipe();defer b.Close()
 b.SetDeadline(time.Now().Add(2*time.Second))
 n:=&Node{}
 go n.share(a,b,"pc",make([]byte,48))
 challenge:=make([]byte,49)
 if _,e:=io.ReadFull(b,challenge);e!=nil{t.Fatal(e)}
 if bytes.Equal(challenge[17:],make([]byte,32)){t.Fatal("missing nonce")}
 b.Write(make([]byte,32))
 var result [1]byte
 if _,e:=io.ReadFull(b,result[:]);e!=nil||result[0]!=0{t.Fatal("auth failure")}
 if _,e:=b.Read(result[:]);e!=io.EOF{t.Fatal("session not closed")}
}

func TestFullSession(t *testing.T){fullSession(t,true);fullSession(t,false)}
func fullSession(t *testing.T,password bool){
 a,b:=net.Pipe();defer b.Close()
 b.SetDeadline(time.Now().Add(4*time.Second))
 key:=bytes.Repeat([]byte{17},48)
 if !password{key=nil}
 n:=&Node{configured:true,pass:key,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{a:"pc"}}
 input:=make(chan uint16,1)
 done:=make(chan struct{})
 go func(){
  defer close(done)
  n.stream(a,a,"pc",key,func()[]byte{return []byte{99}},func(op byte,x,y uint16){if op==1{input<-x}})
 }()
 challenge:=make([]byte,49)
 if _,e:=io.ReadFull(b,challenge);e!=nil{t.Fatal(e)}
 if (challenge[0]==1)!=password {t.Fatal("wrong mode")}
 reply:=challenge[17:]
 if password{reply=proof(key[16:],challenge[1:])}
 if _,e:=b.Write(reply);e!=nil{t.Fatal(e)}
 payload:=make([]byte,11)
 if _,e:=io.ReadFull(b,payload);e!=nil||!bytes.Equal(payload,[]byte{1,0,0,0,1,99,0,0,0,1,99}){t.Fatal("frame",e)}
 if _,e:=b.Write([]byte{1,0,45,0,32});e!=nil{t.Fatal(e)}
 select{case x:=<-input:if x!=45{t.Fatal(x)};case <-time.After(time.Second):t.Fatal("input")}
 n.SetHost(false)
 select{case <-done:case <-time.After(time.Second):t.Fatal("session survived revocation")}
}

func TestAccountAccessRequiresVerifiedSession(t *testing.T){
 for _,reason:=range []string{"unconfigured","unknown","paused","removed","password","logout"}{
  t.Run(reason,func(t *testing.T){
   a,b:=net.Pipe();defer b.Close()
   b.SetDeadline(time.Now().Add(2*time.Second))
   n:=&Node{configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{a:"pc"}}
   switch reason{
   case "unconfigured": n.configured=false
   case "unknown": delete(n.sessions,a)
   case "paused": n.host=false
   case "removed": n.info.Peers[0].Removed=true
   case "password": n.pass=make([]byte,48)
   case "logout": n.info.Signout="pending"
   }
   go n.share(a,a,"pc",nil)
   var g [49]byte
   if _,e:=io.ReadFull(b,g[:]);e!=nil{t.Fatal(e)}
   if _,e:=b.Write(g[17:]);e!=nil{t.Fatal(e)}
   if _,e:=b.Read(g[:1]);e!=io.EOF{t.Fatal("accepted invalid session",e)}
  })
 }
}

func TestLocalTicket(t *testing.T){
 for _,valid:=range []bool{false,true}{
  a,b:=net.Pipe()
  var key [32]byte
  key[31]=1
  sent:=key
  if !valid{sent[31]=0}
  go b.Write(sent[:])
  if localAccess(a,key)!=valid{t.Fatal("ticket mismatch")}
  a.Close();b.Close()
 }
}
