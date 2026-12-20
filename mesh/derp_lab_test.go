package mesh

import (
 "bytes"
 "context"
 "encoding/binary"
 "fmt"
 "net/http"
 "encoding/json"
 "tailscale.com/tailcfg"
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
// desktop. Bound the relay workload to 64 synthetic 1080p frames.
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
// Forward actual production writes as they arrive; do not stage the
// entire frame locally before starting a network measurement.
type labStream struct{
 net.Conn
 peer labPeer
 payload bytes.Buffer
}
func(s *labStream)SetWriteDeadline(time.Time)error{return nil}
func(s *labStream)Write(data []byte)(int,error){
 for sent:=0;sent<len(data);{
  end:=min(len(data),sent+12000)
  pkt:=make([]byte,4,12004)
  binary.BigEndian.PutUint32(pkt,uint32(s.payload.Len()))
  if e:=s.peer.send(append(pkt,data[sent:end]...));e!=nil{return sent,e}
  s.payload.Write(data[sent:end])
  sent=end
 }
 return len(data),nil
}
func liveFrameProbe(t *testing.T,l *net.TCPListener,region string){
 url,count:="https://derp7e.tailscale.com/derp",23
 if region=="NYC"{url,count="https://derp1f.tailscale.com/derp",11}
 l.SetDeadline(time.Now().Add(10*time.Second))
 conn,err:=l.Accept()
 if err!=nil{t.Fatal(err)}
 defer conn.Close()
 conn.SetDeadline(time.Now().Add(32*time.Second))
 if os.Getenv("PIGDESK_LIVE_LAB")!="1"{return}
 ctx,cancel:=context.WithTimeout(context.Background(),25*time.Second)
 defer cancel()
 if len(region)==4&&region[:3]=="HKG"{
  index:=int(region[3]-'1')
  count=7
  url=""
  client:=http.Client{Timeout:4*time.Second}
  res,e:=client.Get("https://login.tailscale.com/derpmap/default")
  if e!=nil{t.Log("HKG relay unavailable");return}
  defer res.Body.Close()
  var dm tailcfg.DERPMap
  if json.NewDecoder(io.LimitReader(res.Body,2<<20)).Decode(&dm)!=nil{return}
  for _,l:=range relayLines(&dm){
   if l.Code=="hkg"&&index>=0&&index<len(l.endpoints){url="https://"+l.endpoints[index].host+"/derp";t.Log(region,"endpoint",url);break}
  }
  if url==""{t.Log("HKG relay unavailable");return}
 }
 mon:=netmon.NewStatic()
 defer mon.Close()
 a,b:=labPeer{k:key.NewNode()},labPeer{k:key.NewNode()}
 a.remote,b.remote=b.k.Public(),a.k.Public()
 for _,peer:=range []*labPeer{&a,&b}{
  peer.client,err=derphttp.NewClient(peer.k,url,logger.Discard,mon)
  if err!=nil{t.Log(region,"relay unavailable",err);return}
  defer peer.client.Close()
  if err=peer.client.Connect(ctx);err!=nil{t.Log(region,"relay unavailable",err);return}
 }
 stop:=context.AfterFunc(ctx,func(){a.client.Close();b.client.Close()})
 defer stop()
 p:=editorVideo()
 var w,old relayWriter
 // Prime both encoders off-network. The relay warmup below uses a third
 // writer so neither measured writer starts with a cold compression pool.
 for _,encode:=range []func(net.Conn,*videoWriter,video)(int,error){old.baselineBands,w.bands}{
  if _,e:=encode(&wireSink{},&videoWriter{},p);e!=nil{t.Fatal(e)}
 }
 var warm relayWriter
 if _,err=conn.Write([]byte{1});err!=nil{return}
 extra:=0
 if count==7{extra=3}
 for i:=0;i<count+extra;i++{
  // Time a small request and echo separately from encoding and ADB.
  // The mobile timer only starts after the ready byte.
  probe:=[]byte{0xea,byte(i)}
  begin:=time.Now()
  if e:=a.send(probe);e!=nil{return}
  got,e:=b.read()
  if e!=nil||!bytes.Equal(got,probe){return}
  if e=b.send(got);e!=nil{return}
  echo,e:=a.read()
  if e!=nil||!bytes.Equal(echo,probe){return}
  rtt:=time.Since(begin)
  if _,e=conn.Write([]byte{2});e!=nil{return}
  var req [1]byte
  if _,err=io.ReadFull(conn,req[:]);err!=nil{return}
  if i>=5&&i<=12&&i<count-6{
   p.bands.prior=append([]byte(nil),p.bands.pixels...)
   p.bands.reuse,p.bands.narrow=true,true
   if i>=9{
    // Model a small intervening patch to the first band. The patch is
    // local test setup, excluded from the subsequent refresh measurement.
    p.bands.prior[0]=0
    p.bands.dirty=touchedBands(1080,0,16)
    p.bands.reuse=i==10||i==11
   }
   // Alternate the same two surfaces. Each revision sees both transitions.
   for y:=0;y<1080;y++{
    left,right:=0,1920
    if y>=288&&y<720{if i>=9{continue};left,right=32,64}
    for x:=left;x<right;x++{p.bands.pixels[(y*1920+x)*4]^=32}
   }
  }
  if i==13{p=editorVideo()}
  if i>=count-6&&i<count-2{
   // Same independent 1080p scene on both encoders. Flip every RGB
   // channel for the first pair, restore every pixel for the second.
   if i==count-6||i==count-4{
    for k:=0;k<len(p.bands.pixels);k+=4{for j:=0;j<3;j++{p.bands.pixels[k+j]^=255}}
   }
   p.bands.force=true;p.bands.ink=true;p.bands.lead=true
   p.bands.planar=true;p.bands.vertical=true;p.bands.fastMasks=i==count-5||i==count-3
  }
  if i==count-2{
   p.bands.lead=false;p.bands.ink=false;p.bands.force=false
   p.bands.prior=append([]byte(nil),p.bands.pixels...)
   p.bands.reuse=true
   for y:=0;y<1080;y++{
    for x:=0;x<1920;x+=64{
     off:=(y*1920+x)*4
     copy(p.bands.pixels[off:],[]byte{250,1,131,255})
    }
   }
  }
  if i==count-1{p.bands.sparse=true}
  if i==count{
   p=editorVideo()
   p.bands.ink,p.bands.lead,p.bands.revisit,p.bands.planar=true,true,true,true
  }else if i>count{
   for j:=0;j<len(p.bands.pixels);j+=4{p.bands.pixels[j]^=255}
  }
  stamp:=time.Now()
  if err=a.send([]byte{byte(i)});err!=nil{t.Log(region,"relay send",err);return}
  incoming,e:=b.read()
  if e!=nil||!bytes.Equal(incoming,[]byte{byte(i)}){t.Log(region,"relay request",e);return}
  requestTime:=time.Since(stamp)
  sink:=&labStream{peer:b}
  encode:=w.bands
  label:="150"
  if i==1||i==4||i==5||i==8||i==9||i==12||i==14||i==15{encode=old.baselineBands;label="149"}
  if region=="NYC"{encode=w.bands;label="150"}
  if i==0{label="warmup";encode=warm.bands}
  if i>=count-6&&i<count-2{
   encode=w.bands;label="161-full"
   if p.bands.fastMasks{label="162-full"}
  }
  if i>=count-2{
   encode=w.bands
   label="153"
   if i==count-1{label="154"}
  }
  if i>=count{label="157-revisit"}
  var received bytes.Buffer
  result:=make(chan error,1)
  go func(){
   for{
    part,e:=a.read()
    if e!=nil{result<-e;return}
    if len(part)<4||int(binary.BigEndian.Uint32(part))!=received.Len()||received.Len()+len(part)-4>600000{
     result<-fmt.Errorf("unexpected relay offset");return
    }
    if len(part)==4{result<-nil;return}
    received.Write(part[4:])
    if _,e=conn.Write(part[4:]);e!=nil{result<-e;return}
   }
  }()
  n,e:=encode(sink,&videoWriter{},p)
  var end [4]byte
  binary.BigEndian.PutUint32(end[:],uint32(n))
  if e==nil{e=b.send(end[:])}
  if e!=nil{a.client.Close();<-result;t.Log(region,"relay write",e);return}
  if e=<-result;e!=nil{t.Log(region,"relay interrupted",e);return}
  if n!=received.Len()||!bytes.Equal(sink.payload.Bytes(),received.Bytes()){t.Fatal("relay mismatch")}
  t.Logf("%s relay codec=%s rtt=%d request=%d frame=%d verified=%d elapsed=%d",region,label,rtt.Milliseconds(),requestTime.Milliseconds(),i,n,time.Since(stamp).Milliseconds())
 }
}
