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
   start:=[]byte{28,1,2,3,4,5,6}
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

func TestRetryBeforeGreeting(t *testing.T){
 l,err:=net.Listen("tcp4","127.0.0.1:0")
 if err!=nil{t.Fatal(err)}
 defer l.Close()
 go func(){
  for i:=0;i<2;i++ {
   c,e:=l.Accept()
   if e!=nil{return}
   if i==1 {c.Write([]byte("welcome"))}
   c.Close()
  }
 }()
 ctx,cancel:=context.WithTimeout(context.Background(),4*time.Second)
 defer cancel()
 c,err:=dialGreeting(ctx,l.Addr().String())
 if err!=nil{t.Fatal(err)}
 defer c.Close()
 data,err:=io.ReadAll(c)
 if err!=nil||string(data)!="welcome"{t.Fatal("incorrect greeting after retry",err)}
}
