package mesh
import(
 "bytes"
 "encoding/binary"
 "image"
 "testing"
 "time"
)

func TestRelayInk(t *testing.T){
 p:=editorVideo()
 img:=&image.RGBA{Pix:p.bands.pixels,Stride:p.width*4,Rect:image.Rect(0,0,p.width,p.height)}
 var r relayWriter
 for phase:=0;phase<2;phase++{
  if phase==1{for i:=0;i<len(img.Pix);i+=4{img.Pix[i]^=255;img.Pix[i+1]^=255;img.Pix[i+2]^=255}}
  p.bands.force=true
  p.bands.ink=false
  start:=time.Now()
  old,e:=r.bands(&wireSink{},&videoWriter{},p)
  if e!=nil{t.Fatal(e)}
  before:=time.Since(start)
  p.bands.ink=true
  start=time.Now()
  size,e:=r.bands(&wireSink{},&videoWriter{},p)
  if e!=nil||size>=old{t.Fatal("full frame",size,old,e)}
  t.Logf("independent full phase=%d legacy=%d ink=%d encode=%v -> %v",phase,old,size,before,time.Since(start))
  for y:=0;y<p.height;y+=144{
   b:=r.encodeBand(img,p,y,144)
   if b.kind!=20{continue}
   pixels:=img.Pix[y*img.Stride:b.end*img.Stride]
   dst:=make([]byte,len(pixels))
   if !DecodeInk(b.data,dst)||!bytes.Equal(pixels,dst){t.Fatal("RGB mismatch",y)}
   if DecodeInk(b.data[:len(b.data)-1],dst)||DecodeInk(b.data,dst[:len(dst)-1])||DecodeInk(append(b.data,1),dst){t.Fatal("malformed input")}
  }
 }
}

func TestRelayInkPaced(t *testing.T){
 p:=editorVideo()
 p.bands.force=true
 var r relayWriter
 for _,enabled:=range []bool{false,true}{
  p.bands.ink=enabled
  start:=time.Now()
  size,err:=r.bands(editorPacer{&wireSink{}},&videoWriter{},p)
  if err!=nil{t.Fatal(err)}
  t.Logf("independent full 4Mbps ink=%t bytes=%d elapsed=%v",enabled,size,time.Since(start))
 }
}

type leadSink struct{
 wireSink
 start time.Time
 first time.Duration
}
func(s *leadSink)Write(p []byte)(int,error){
 if s.first==0{s.first=time.Since(s.start)}
 return s.wireSink.Write(p)
}
func TestRelayLead(t *testing.T){
 p:=editorVideo()
 p.bands.force,p.bands.ink=true,true
 for _,lead:=range []bool{false,true}{
  var r relayWriter
  p.bands.lead=lead
  for pass:=0;pass<3;pass++{
   s:=&leadSink{start:time.Now()}
   size,e:=r.bands(editorPacer{s},&videoWriter{},p)
   if e!=nil{t.Fatal(e)}
   t.Logf("first slice lead=%t bytes=%d first=%v full=%v",lead,size,s.first,time.Since(s.start))
  }
 }
}

func TestRelayLeadReference(t *testing.T){
 p:=editorVideo()
 p.bands.lead,p.bands.ink,p.bands.reuse=true,true,true
 p.bands.prior=append([]byte(nil),p.bands.pixels...)
 for _,dirty:=range []uint16{0,2,4}{
  p.bands.dirty=dirty
  s:=&wireSink{}
  if _,err:=(&relayWriter{}).bands(s,&videoWriter{},p);err!=nil{t.Fatal(err)}
  for i:=0;i<8;i++{
   head:=s.payload.Next(4)
   if len(head)!=4{t.Fatal("missing strip",i)}
   data:=s.payload.Next(int(binary.BigEndian.Uint32(head)&0xffffff))
   changed:=dirty&(1<<uint(i))!=0
   if (head[0]==15)==changed{t.Fatal("incorrect reuse",dirty,i)}
   if head[0]==15{
    y,h:=i*144,144
    if dirty&3==0{
     if i==0{h=96}
     if i==1{y,h=96,192}
    }
    if i==7{h=72}
    if int(binary.BigEndian.Uint16(data))!=y||int(binary.BigEndian.Uint16(data[2:]))!=h{t.Fatal("reference geometry",i)}
   }
  }
  if s.payload.Len()!=0{t.Fatal("extra data")}
 }
}
