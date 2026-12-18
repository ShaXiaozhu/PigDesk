package mesh

import (
 "bytes"
 "context"
 "errors"
 "io"
 "net"
 "testing"
 "time"
)

func TestDesktopGreetingAndHandoff(t *testing.T){
 for _,mode:=range []string{"silent-close","success","revoke"}{
  t.Run(mode,func(t *testing.T){
   a,b:=net.Pipe()
   defer b.Close()
   b.SetDeadline(time.Now().Add(3*time.Second))
   var slot reservation
   defer slot.discard()
   start:=[]byte{0,1,2,3,4,5,6}
   go func(){
    if !readRequest(b)||mode=="silent-close"{b.Close();return}
    b.Write(start)
   }()
   err:=slot.prepare(context.Background(),func(context.Context,net.Conn)(net.Conn,error){return a,nil})
   if mode=="silent-close"{
    if !errors.Is(err,errGreeting)||slot.take()!=nil{t.Fatal("refused desktop declared ready")}
    return
   }
   if err!=nil{t.Fatal(err)}
   if slot.needsPassword(){t.Fatal("unexpected password prompt")}
   if mode=="revoke"{
    slot.discard()
    if slot.take()!=nil{t.Fatal("revoked stream reused")}
    return
   }
   c:=slot.take()
   if c==nil || slot.take()!=nil{t.Fatal("stream must be handed off once")}
   defer c.Close()
   buf:=make([]byte,len(start))
   if _,err=io.ReadFull(c,buf);err!=nil||!bytes.Equal(buf,start){t.Fatal("lost desktop greeting",err)}
   go c.Write([]byte("reply"))
   if _,err=io.ReadFull(b,buf[:5]);err!=nil||string(buf[:5])!="reply"{t.Fatal("reverse transfer failed",err)}
  })
 }
}

