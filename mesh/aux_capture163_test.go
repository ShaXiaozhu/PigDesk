package mesh

import (
 "bytes"
 "encoding/binary"
 "io"
 "net"
 "testing"
 "time"
)

// The controller deliberately leaves the first auxiliary status write
// blocked on net.Pipe. Capture must still run, with the same frame options,
// then the status, layout and image must be read in their original order.
func TestRelayAuxiliaryCapture163(t *testing.T){
 if list,_:=screens();len(list)>0{
  p,_:=(options{fast:true}).resolve(list,profiles[2])
  if p.width*p.height<480000||p.height<256{t.Skip("display too small for band capture")}
 }
 a,b:=net.Pipe()
 defer b.Close()
 b.SetDeadline(time.Now().Add(5*time.Second))
 n:=&Node{configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{a:"pc"}}
 entered:=make(chan bool,1)
 stopped:=make(chan struct{})
 go func(){
  defer close(stopped)
  n.stream(a,a,"pc",nil,func(p video)[]byte{
   select{case entered<-(p.bands!=nil&&p.deferred==nil&&!p.avc):default:}
   return []byte{42}
  },func(byte,uint16,uint16){})
 }()
 read:=func(size int)[]byte{
  buf:=make([]byte,size)
  if _,err:=io.ReadFull(b,buf);err!=nil{t.Fatal(err)}
  return buf
 }
 greeting:=read(49)
 go b.Write(append(greeting[17:],12,0,0,252,63,10,2,0,0,1))
 if read(1)[0]!=1{t.Fatal("handshake")}
 // Until here no bytes of the status packet have been read. On the old
 // serial path this wait could not succeed until the status was consumed.
 select{
 case ok:=<-entered:if !ok{t.Fatal("unexpected capture options")}
 case <-time.After(2*time.Second):t.Fatal("capture waited for auxiliary status delivery")
 }
 nextPacket:=func(kind byte)[]byte{
  head:=binary.BigEndian.Uint32(read(4))
  if byte(head>>24)!=kind{t.Fatalf("unexpected packet kind %d (want %d)",head>>24,kind)}
  return read(int(head&0xffffff))
 }
 if data:=nextPacket(2);len(data)!=8||data[0]!=2{t.Fatal("timing status",data)}
 if data:=nextPacket(3);len(data)<8{t.Fatal("layout",data)}
 if data:=nextPacket(0);!bytes.Equal(data,[]byte{42}){t.Fatal("image",data)}
 b.Close()
 select{case <-stopped:case <-time.After(time.Second):t.Fatal("stream did not release writer on close")}
 t.Log("production stream: admitted capture progressed with a blocked status write; wire order unchanged")
}

func TestRelayAuxiliaryJoin163(t *testing.T){
 // The writer fails after capture completes. Capture ownership may not
 // be released, and the caller may not send another packet, before join.
 started,finished,release:=make(chan struct{}),make(chan struct{}),make(chan struct{})
 type result struct{img []byte;elapsed time.Duration;err error}
 done:=make(chan result,1)
 go func(){
  img,elapsed,err:=captureWithAuxiliary(video{},func(video)[]byte{
   <-started
   close(finished)
   return []byte{42}
  },func()error{
   close(started)
   <-release
   return io.ErrClosedPipe
  },true)
  done<-result{img,elapsed,err}
 }()
 select{
 case <-finished:
 case <-time.After(time.Second):close(release);t.Fatal("capture and write were serialized")
 }
 select{case <-done:close(release);t.Fatal("returned without joining writer");default:}
 close(release)
 select{
 case r:=<-done:
  if r.err!=io.ErrClosedPipe||!bytes.Equal(r.img,[]byte{42}){t.Fatal("lost joined result or write failure",r)}
 case <-time.After(time.Second):t.Fatal("writer join never finished")
 }
 // Do not change the legacy and deferred/preview cadence/error contract.
 captured:=false
 img,_,err:=captureWithAuxiliary(video{},func(video)[]byte{captured=true;return nil},func()error{return io.ErrClosedPipe},false)
 if captured||img!=nil||err!=io.ErrClosedPipe{t.Fatal("serial failure started capture")}
 order:=0
 img,_,err=captureWithAuxiliary(video{},func(video)[]byte{
  if order!=1{t.Error("serial capture before auxiliary")}
  order=2
  return []byte{43}
 },func()error{order=1;return nil},false)
 if order!=2||err!=nil||!bytes.Equal(img,[]byte{43}){t.Fatal("serial path changed")}
}
