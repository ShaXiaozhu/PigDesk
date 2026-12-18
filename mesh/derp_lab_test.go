package mesh

import (
 "bytes"
 "context"
 "encoding/binary"
 "fmt"
 "io"
 "net"
 "os"
 "testing"
 "time"

 "tailscale.com/derp"
 "tailscale.com/derp/derphttp"
 "tailscale.com/net/netmon"
 "tailscale.com/types/key"
 "tailscale.com/types/logger"
)

// Test-only pair with fresh node identities, no user tailnet, no real
// desktop. Bound the relay workload to five synthetic 1080p frames.
type labPeer struct{
 k key.NodePrivate
 remote key.NodePublic
 client *derphttp.Client
}
func(p labPeer)send(b []byte)error{return p.client.Send(p.remote,p.k.SealTo(p.remote,b))}
func(p labPeer)read()([]byte,error){
 for{
  msg,err:=p.client.Recv()
  if err!=nil{return nil,err}
  packet,ok:=msg.(derp.ReceivedPacket)
  if !ok||packet.Source!=p.remote{continue}
  b,ok:=p.k.OpenFrom(p.remote,packet.Data)
  if !ok{return nil,fmt.Errorf("invalid test packet")}
  return b,nil
 }
}
func liveFrameProbe(t *testing.T,l *net.TCPListener){
 l.SetDeadline(time.Now().Add(10*time.Second))
 conn,err:=l.Accept()
 if err!=nil{t.Fatal(err)}
 defer conn.Close()
 conn.SetDeadline(time.Now().Add(32*time.Second))
 if os.Getenv("PIGDESK_LIVE_LAB")!="1"{return}
 ctx,cancel:=context.WithTimeout(context.Background(),25*time.Second)
 defer cancel()
 mon:=netmon.NewStatic()
 defer mon.Close()
 a,b:=labPeer{k:key.NewNode()},labPeer{k:key.NewNode()}
 a.remote,b.remote=b.k.Public(),a.k.Public()
 for _,peer:=range []*labPeer{&a,&b}{
  peer.client,err=derphttp.NewClient(peer.k,"https://derp7e.tailscale.com/derp",logger.Discard,mon)
  if err!=nil{t.Log("Tokyo relay unavailable",err);return}
  defer peer.client.Close()
  if err=peer.client.Connect(ctx);err!=nil{t.Log("Tokyo relay unavailable",err);return}
 }
 stop:=context.AfterFunc(ctx,func(){a.client.Close();b.client.Close()})
 defer stop()
 p:=editorVideo()
 var w,old relayWriter
 if _,err=conn.Write([]byte{1});err!=nil{return}
 for i:=0;i<5;i++{
  var req [1]byte
  if _,err=io.ReadFull(conn,req[:]);err!=nil{return}
  stamp:=time.Now()
  if err=a.send([]byte{byte(i)});err!=nil{t.Log("Tokyo relay send",err);return}
  incoming,e:=b.read()
  if e!=nil||!bytes.Equal(incoming,[]byte{byte(i)}){t.Log("Tokyo relay request",e);return}
  requestTime:=time.Since(stamp)
  sink:=&wireSink{}
  encode:=w.bands
  label:="148"
  if i==1||i==4{encode=old.baselineBands;label="147"}
  if i==0{label="warmup"}
  n,e:=encode(sink,&videoWriter{},p)
  if e!=nil||n>600000{t.Fatal("frame encode",n,e)}
  data:=sink.payload.Bytes()
  for off:=0;off<n;off+=12000{
   part:=make([]byte,4,12004)
   binary.BigEndian.PutUint32(part,uint32(off))
   if err=b.send(append(part,data[off:min(n,off+12000)]...));err!=nil{t.Log("Tokyo relay response",err);return}
  }
  for off:=0;off<n;{
   part,e:=a.read()
   if e!=nil||len(part)<5||int(binary.BigEndian.Uint32(part))!=off{t.Log("Tokyo relay interrupted",e);return}
   end:=off+len(part)-4
   if end>n||!bytes.Equal(data[off:end],part[4:]){t.Fatal("relay mismatch")}
   if _,e=conn.Write(part[4:]);e!=nil{return}
   off=end
  }
  t.Logf("Tokyo relay version=%s request=%v frame=%d verified=%d elapsed=%v",label,requestTime,i,n,time.Since(stamp))
 }
}
