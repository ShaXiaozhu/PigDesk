package mesh
import(
 "bytes"
 "encoding/binary"
 "testing"
 "time"
)
func TestRelayReturnToPage(t *testing.T){
 p:=editorVideo()
 p.bands.lead=true;p.bands.ink=true;p.bands.revisit=true
 var r relayWriter
 var slots [24][]byte
 var original []byte
 for i:=0;i<4;i++{
  if i==1||i==2{for j:=0;j<len(p.bands.pixels);j+=4{p.bands.pixels[j]^=255}}
  if i==3{p.bands.force=true}
  s:=&wireSink{}
  start:=time.Now()
  size,e:=r.bands(editorPacer{s},&videoWriter{},p)
  if e!=nil{t.Fatal(e)}
  var got bytes.Buffer
  for s.payload.Len()>0{
   h:=s.payload.Next(4)
   b:=s.payload.Next(int(binary.BigEndian.Uint32(h)&0xffffff))
   if h[0]==21{
    if i==3{t.Fatal("cache used in probe")}
    id:=int(b[0])
    if len(b)>1{slots[id]=bytes.Clone(b[1:])}
    got.Write(slots[id])
   }else{got.WriteByte(h[0]);got.Write(b)}
  }
  if i==0{original=bytes.Clone(got.Bytes())}
  if i>=2&&!bytes.Equal(original,got.Bytes()){t.Fatal("changed wire payload",i)}
  if i==2&&size>64||i==3&&size<4096{t.Fatal("unexpected size",size)}
  t.Logf("page return 4Mbps pass=%d bytes=%d elapsed=%v",i,size,time.Since(start))
 }
}
