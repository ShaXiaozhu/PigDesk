package mesh
import(
 "bytes"
 "image"
 "testing"
 "time"
)

// Assert exact RGBA recovery on both the quick lead and dense tail.
// Decode actual production buffers, including the rebalanced second strip.
func TestRelayFirst159(t *testing.T){
 p:=editorVideo()
 p.bands.ink=true
 p.bands.force=true
 img:=&image.RGBA{Pix:p.bands.pixels,Stride:p.width*4,Rect:image.Rect(0,0,p.width,p.height)}
 var r relayWriter
 for _,y:=range []int{0,96,288,432,576,720,864,1008}{
  rows:=144
  if y==0{rows=96}
  if y==96{rows=192}
  b:=r.encodeBand(img,p,y,rows)
  raw:=img.Pix[y*img.Stride:b.end*img.Stride]
  dst:=make([]byte,len(raw))
  st:=time.Now()
  if b.kind!=20||!DecodeInk(b.data,dst)||!bytes.Equal(raw,dst){t.Fatal("not exact",y,b.kind)}
  t.Logf("strip159 y=%d bytes=%d decodeAndCompare=%v",y,len(b.data),time.Since(st))
 }
}

func TestRelayLossless160(t *testing.T){
 p:=editorVideo()
 p.bands.ink,p.bands.lead,p.bands.force=true,true,true
 var old int
 for _,enabled:=range []bool{false,true}{
  p.bands.planar=enabled
  var r relayWriter
  var sink wireSink
  st:=time.Now()
  size,err:=r.bands(editorPacer{&sink},&videoWriter{},p)
  if err!=nil{t.Fatal(err)}
  t.Logf("full160 planar=%t bytes=%d 4Mbps=%v",enabled,size,time.Since(st))
  if !enabled{old=size}else if size>=old{t.Fatal("larger frame",size,old)}
  y,n:=0,0
  for sink.payload.Len()>0{
   head:=sink.payload.Next(4)
   if len(head)!=4||head[0]!=20{t.Fatal("unexpected kind",head)}
   data:=sink.payload.Next(int(head[1])<<16|int(head[2])<<8|int(head[3]))
   if len(data)<11||int(data[0])*256+int(data[1])!=y{t.Fatal("row")}
   h:=int(data[4])*256+int(data[5])
   dst:=make([]byte,1920*h*4)
   if !DecodeInk(data,dst)||!bytes.Equal(dst,p.bands.pixels[y*1920*4:(y+h)*1920*4]){t.Fatal("lossless",y)}
   if data[6]&128!=0{
    n++
    if DecodeInk(data[:len(data)-1],dst){t.Fatal("truncated")}
   }
   y+=h
  }
  if y!=1080||enabled!=(n>0){t.Fatal("negotiation",y,n)}
 }
}
