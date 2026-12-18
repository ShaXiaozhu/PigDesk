package mesh
import("testing";"os";"encoding/binary";"fmt")
func TestHostedSamples(t *testing.T){
 if os.Getenv("PIGDESK_LAB")!="1"||os.Getenv("RUNNER_OS")!="Linux"{t.Skip()}
 for _,on:=range []bool{false,true}{
  sink:=&wireSink{}
  var r relayWriter
  p:=video{profile:profile{quality:86},width:1920,height:1080,bands:&bandFrame{pixels:desktopFixture(1920,1080).Pix},screenPNG:on}
  if _,err:=r.bands(sink,&videoWriter{},p);err!=nil{t.Fatal(err)}
  for i:=0;sink.payload.Len()>0;i++{
   h:=binary.BigEndian.Uint32(sink.payload.Next(4))
   data:=sink.payload.Next(int(h&0xffffff))
   if h>>24!=12{t.Fatal("unexpected packet",h>>24)}
   if err:=os.WriteFile(fmt.Sprintf("../samples/%t-%d",on,i),data[2:],0600);err!=nil{t.Fatal(err)}
  }
 }
}
