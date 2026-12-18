package mesh
import("net";"testing";"time";"io";"bytes")
func TestRejectWrongPassword(t *testing.T){
 a,b:=net.Pipe();defer b.Close()
 b.SetDeadline(time.Now().Add(2*time.Second))
 n:=&Node{}
 go n.share(a,b,"pc",make([]byte,48))
 challenge:=make([]byte,48)
 if _,e:=io.ReadFull(b,challenge);e!=nil{t.Fatal(e)}
 if bytes.Equal(challenge[16:],make([]byte,32)){t.Fatal("missing nonce")}
 b.Write(make([]byte,32))
 var result [1]byte
 if _,e:=io.ReadFull(b,result[:]);e!=nil||result[0]!=0{t.Fatal("auth failure")}
 if _,e:=b.Read(result[:]);e!=io.EOF{t.Fatal("session not closed")}
}

func TestFullSession(t *testing.T){
 a,b:=net.Pipe();defer b.Close()
 b.SetDeadline(time.Now().Add(4*time.Second))
 key:=bytes.Repeat([]byte{17},48)
 n:=&Node{pass:key,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{a:"pc"}}
 input:=make(chan uint16,1)
 done:=make(chan struct{})
 go func(){
  defer close(done)
  n.stream(a,a,"pc",key,func()[]byte{return []byte{99}},func(op byte,x,y uint16){if op==1{input<-x}})
 }()
 challenge:=make([]byte,48)
 if _,e:=io.ReadFull(b,challenge);e!=nil{t.Fatal(e)}
 if _,e:=b.Write(proof(key[16:],challenge));e!=nil{t.Fatal(e)}
 payload:=make([]byte,11)
 if _,e:=io.ReadFull(b,payload);e!=nil||!bytes.Equal(payload,[]byte{1,0,0,0,1,99,0,0,0,1,99}){t.Fatal("frame",e)}
 if _,e:=b.Write([]byte{1,0,45,0,32});e!=nil{t.Fatal(e)}
 select{case x:=<-input:if x!=45{t.Fatal(x)};case <-time.After(time.Second):t.Fatal("input")}
 n.SetHost(false)
 select{case <-done:case <-time.After(time.Second):t.Fatal("session survived revocation")}
}
