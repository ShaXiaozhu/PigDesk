package mesh

import(
 "encoding/binary"
 "io"
 "net"
 "testing"
 "time"
)

// Use a real TCP stream, with the receiver deliberately withholding ACKs.
// The payloads are stand-ins: only transport ordering and timing are under test.
func TestRelayControlDuringBackpressure(t *testing.T){
 l,e:=net.Listen("tcp4","127.0.0.1:0")
 if e!=nil{t.Fatal(e)}
 defer l.Close()
 client,e:=net.DialTimeout("tcp4",l.Addr().String(),time.Second)
 if e!=nil{t.Fatal(e)}
 defer client.Close()
 host,e:=l.Accept()
 if e!=nil{t.Fatal(e)}
 client.SetDeadline(time.Now().Add(5*time.Second))
 n:=&Node{configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{host:"pc"}}
 seq:=0
 go n.stream(host,host,"pc",nil,func(p video)[]byte{
  if !p.scroll{return []byte{99}}
  seq++
  if seq==1{return []byte{99}}
  b:=make([]byte,1026)
  b[0],b[1]='P','D'
  return b
 },func(byte,uint16,uint16){})
 read:=func(size int)[]byte{
  b:=make([]byte,size)
  if _,err:=io.ReadFull(client,b);err!=nil{t.Fatal(err)}
  return b
 }
 g:=read(49)
 hello:=append(g[17:],12,0,0,220,31,10,1,0,0,1)
 if _,e:=client.Write(hello);e!=nil{t.Fatal(e)}
 if read(1)[0]!=1{t.Fatal("auth")}
 patches:=0
 var start,asked time.Time
 for i:=0;i<60;i++{
  head:=read(4)
  data:=read(int(binary.BigEndian.Uint32(head)&0xffffff))
  switch head[0]{
  case 0:client.Write(make([]byte,5))
  case 8:
   patches++
   if patches==1{start=time.Now()}
   if patches==4{
    asked=time.Now()
    client.Write([]byte{10,1,0,0,2})
   }
   if patches>4{t.Fatal("exceeded cold burst")}
  case 2:
   if data[3]==2&&patches==4{
    t.Logf("four patches without ACK, first to fourth=%v, status under backpressure=%v",asked.Sub(start),time.Since(asked))
    return
   }
  }
 }
 t.Fatal("status blocked")
}

func TestRelayColdLimits(t *testing.T){
 g:=linkGuard{enabled:true,level:4}
 var w frameWindow
 w.push(8,2048,true,time.Now())
 w.push(8,2048,true,time.Now())
 if !g.preview(&w){t.Fatal("no overlap")}
 w.pace.cooldown=2
 if g.preview(&w){t.Fatal("growing queue")}
 w.pace.cooldown=0
 w.push(8,1024,true,time.Now())
 if g.preview(&w){t.Fatal("exceeded byte budget")}
}

// Pace the production sender on loopback. The fixed delays are synthetic,
// not a measurement of DERP or a user's ISP.
type labPacer struct{net.Conn; next time.Time}
func(p *labPacer)Write(b []byte)(int,error){
 if now:=time.Now();now.After(p.next){p.next=now}
 p.next=p.next.Add(time.Duration(len(b))*8*time.Microsecond) // 1 Mbit/s
 time.Sleep(time.Until(p.next))
 return p.Conn.Write(b)
}

func TestRelayPacedDesktop(t *testing.T){
 if testing.Short(){t.Skip()}
 img:=desktopFixture(1280,720)
 for _,enabled:=range []bool{false,true}{
  l,e:=net.Listen("tcp4","127.0.0.1:0")
  if e!=nil{t.Fatal(e)}
  client,e:=net.DialTimeout("tcp4",l.Addr().String(),time.Second)
  if e!=nil{t.Fatal(e)}
  host,e:=l.Accept();l.Close()
  if e!=nil{t.Fatal(e)}
  client.SetDeadline(time.Now().Add(10*time.Second))
  start:=time.Now()
  sent:=make(chan error,1)
  go func(){
   defer host.Close()
   time.Sleep(280*time.Millisecond)
   var r relayWriter
   p:=video{profile:profile{quality:68},width:1280,height:720,bands:&bandFrame{pixels:img.Pix},screenPNG:enabled}
   _,err:=r.bands(&labPacer{Conn:host},&videoWriter{},p)
   sent<-err
  }()
  var first time.Duration
  for i:=0;i<8;i++{
   var head [4]byte
   if _,err:=io.ReadFull(client,head[:]);err!=nil{t.Fatal(err)}
   size:=binary.BigEndian.Uint32(head[:])&0xffffff
   if _,err:=io.CopyN(io.Discard,client,int64(size));err!=nil{t.Fatal(err)}
   if first==0{first=time.Since(start)}
  }
  client.Close()
  if err:=<-sent;err!=nil{t.Fatal(err)}
  t.Logf("loopback, 1Mbps + 280ms forward delay, PNG allowed=%t first=%v complete=%v",enabled,first,time.Since(start))
 }
}
