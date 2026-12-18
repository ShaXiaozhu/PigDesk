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
func TestMotionScaling(t *testing.T){
 for _,mode:=range []string{"jpeg","record","avc","manual"}{
  o:=options{fast:true,patch:mode!="record",avc:mode=="avc",adaptive:mode!="manual"}
  p,b:=o.resolve([]display{{0,0,1920,1080}},profiles[2])
  original:=p
  scaleMotion(&p,b,3)
  if mode!="jpeg"&&p!=original{t.Fatal("unexpected resize",mode)}
  if mode=="jpeg"&&(p.width!=1056||p.height!=594||p.display!=original.display){t.Fatal(p)}
  if int(b[2])*256+int(b[3])!=p.width||int(b[4])*256+int(b[5])!=p.height{t.Fatal("layout mismatch")}
 }
}
