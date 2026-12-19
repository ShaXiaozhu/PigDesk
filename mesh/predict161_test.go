package mesh
import("bytes";"testing";"time")
func TestRelayLossless161(t *testing.T){
 p:=editorVideo()
 p.bands.ink,p.bands.lead,p.bands.force=true,true,true
 var old int
 for _,enabled:=range []bool{false,true}{
  p.bands.planar=true;p.bands.vertical=enabled
  var r relayWriter
  var sink wireSink
  st:=time.Now()
  size,err:=r.bands(editorPacer{&sink},&videoWriter{},p)
  if err!=nil{t.Fatal(err)}
  t.Logf("full161 vertical=%t bytes=%d 4Mbps=%v",enabled,size,time.Since(st))
  if !enabled{old=size}else if size>=old{t.Error("larger frame",size,old)}
  y,n:=0,0
  for sink.payload.Len()>0{
   head:=sink.payload.Next(4)
   if len(head)!=4||head[0]!=20{t.Fatal("unexpected kind",head)}
   data:=sink.payload.Next(int(head[1])<<16|int(head[2])<<8|int(head[3]))
   if len(data)<11||int(data[0])*256+int(data[1])!=y{t.Fatal("row")}
   h:=int(data[4])*256+int(data[5])
   t.Log("full161 strip",enabled,y,h,len(data),data[6])
   dst:=make([]byte,1920*h*4)
   if !DecodeInk(data,dst)||!bytes.Equal(dst,p.bands.pixels[y*1920*4:(y+h)*1920*4]){t.Fatal("lossless",y)}
   if data[6]&64!=0{
    n++
    if DecodeInk(data[:len(data)-1],dst){t.Fatal("truncated")}
   }
   y+=h
  }
  if y!=1080||enabled!=(n>0){t.Fatal("negotiation",y,n)}
 }
}
func TestRelayFirst161(t *testing.T){
 p:=editorVideo()
 p.bands.force,p.bands.ink,p.bands.lead,p.bands.planar=true,true,true,true
 var writers [2]relayWriter
 var first,full [2]time.Duration
 for i:=0;i<10;i++{
  for j:=0;j<2;j++{
   k:=(i+j)%2
   p.bands.vertical=k==1
   s:=&leadSink{start:time.Now()}
   _,err:=writers[k].bands(editorPacer{s},&videoWriter{},p)
   if err!=nil{t.Fatal(err)}
   first[k]+=s.first
   full[k]+=time.Since(s.start)
  }
 }
 t.Log("full161 mean 4Mbps first and full",first[0]/10,first[1]/10,full[0]/10,full[1]/10)
}
