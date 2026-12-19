package mesh

import(
 "encoding/binary"
 "io"
 "net"
 "sync/atomic"
 "testing"
 "time"
)

func TestRelayInputFrameGate(t *testing.T){
 g:=linkGuard{enabled:true,relay:true,level:2}
 var w frameWindow
 now:=time.Now()
 for i:=0;i<4;i++{w.push(8,1024,true,now)}
 if !g.inputFrame(&w,now)||g.inputFrame(&w,now.Add(time.Second)){t.Fatal("age limit")}
 w.congested=true
 if g.inputFrame(&w,now){t.Fatal("growing queue")}
 w.congested=false
 w.push(0,60000,true,now)
 if g.inputFrame(&w,now){t.Fatal("second screen admitted")}
}

func TestRelayInputFull(t *testing.T){
 a,b:=net.Pipe()
 defer b.Close()
 b.SetDeadline(time.Now().Add(5*time.Second))
 n:=&Node{configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{a:"pc"}}
 img:=editorFixture()
 var clicked atomic.Bool
 seq:=0
 go n.stream(a,a,"pc",nil,func(p video)[]byte{
  seq++
  if seq==1{return []byte{1}}
  if seq<=5{return []byte{'P','D',0,0,0,0,1}}
  if !clicked.Load(){return []byte{}}
  if p.deferred!=nil{*p.deferred=true;return []byte{}}
  if p.bands==nil{return []byte{2}}
  p.bands.pixels=img.Pix[:4*p.width*p.height]
  return []byte{'P','B'}
 },func(op byte,x,y uint16){if op==3{clicked.Store(true)}})
 read:=func(size int)[]byte{
  data:=make([]byte,size)
  if _,err:=io.ReadFull(b,data);err!=nil{t.Fatal(err)}
  return data
 }
 greeting:=read(49)
 go b.Write(append(greeting[17:],12,0,0,252,63,10,2,0,0,1))
 if read(1)[0]!=1{t.Fatal("handshake")}
 patches:=0
 var start time.Time
 for i:=0;i<30;i++{
  header:=binary.BigEndian.Uint32(read(4))
  read(int(header&0xffffff))
  switch header>>24{
  case 0:if patches==0{b.Write(make([]byte,5))}
  case 8:
   patches++
   if patches==4{
    start=time.Now()
    if _,err:=b.Write([]byte{3,0,0,0,0});err!=nil{t.Fatal(err)}
   }
  case 12,13,20:
   if patches!=4||!clicked.Load(){t.Fatal("unexpected frame")}
   t.Logf("credit bypass after four patches without any patch ACK: %v",time.Since(start))
   return
  }
 }
 t.Fatal("screen still blocked")
}
