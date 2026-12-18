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
