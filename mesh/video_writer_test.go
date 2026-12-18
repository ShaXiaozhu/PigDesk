package mesh

import(
 "bytes"
 "net"
 "testing"
 "time"
)

type wireSink struct{
 net.Conn
 payload bytes.Buffer
 calls int
}
func(s *wireSink)SetWriteDeadline(time.Time)error{return nil}
func(s *wireSink)Write(p []byte)(int,error){s.calls++;return s.payload.Write(p)}
func TestVideoWireCompatibility(t *testing.T){
 var w videoWriter
 for _,size:=range []int{1,128,129,2048,8192,8193,65537,123}{
  for _,kind:=range []byte{0,4,8}{
   var old,next wireSink
   data:=bytes.Repeat([]byte{byte(size)},size)
   if packet(&old,kind,data)!=nil||w.send(&next,kind,data)!=nil||
      !bytes.Equal(old.payload.Bytes(),next.payload.Bytes()){t.Fatal(kind,size)}
   if next.calls>2||size<=8192&&next.calls!=1{t.Fatal("split header",size)}
  }
 }
}
