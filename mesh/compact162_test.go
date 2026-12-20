package mesh

import(
 "bytes"
 "compress/zlib"
 "encoding/binary"
 "testing"
 "time"
)

// Run the real strip pipeline with an unchanged 1080p synthetic editor.
// Compare v161 and v162 independently, without any prior-frame cache.
func TestRelayLossless162(t *testing.T){
 p:=editorVideo()
 p.bands.ink,p.bands.lead,p.bands.force,p.bands.planar,p.bands.vertical=true,true,true,true,true
 var old,oldFirst int
 for _,enabled:=range []bool{false,true}{
  p.bands.fastMasks=enabled
  var r relayWriter
  var sink wireSink
  st:=time.Now()
  size,err:=r.bands(editorPacer{&sink},&videoWriter{},p)
  if err!=nil{t.Fatal(err)}
  t.Logf("full162 compact=%t bytes=%d 4Mbps=%v",enabled,size,time.Since(st))
  if !enabled{old=size}else if size>=old{t.Error("larger full frame",size,old)}
  y,n:=0,0
  for sink.payload.Len()>0{
   head:=sink.payload.Next(4)
   if len(head)!=4||head[0]!=20{t.Fatal("unexpected packet kind",head)}
   data:=sink.payload.Next(int(head[1])<<16|int(head[2])<<8|int(head[3]))
   if len(data)<11||int(data[0])*256+int(data[1])!=y{t.Fatal("row")}
   h:=int(data[4])*256+int(data[5])
   t.Log("full162 strip",enabled,y,h,len(data),data[6])
   if y==0{
    if !enabled{oldFirst=len(data)}else if h!=48||len(data)>=oldFirst{t.Error("lead strip",h,len(data),oldFirst)}
   }
   dst:=make([]byte,1920*h*4)
   if !DecodeInk(data,dst)||!bytes.Equal(dst,p.bands.pixels[y*1920*4:(y+h)*1920*4]){t.Fatal("lossless",y)}
   if data[6]&32!=0{
    n++
    if DecodeInk(data[:len(data)-1],dst){t.Fatal("truncated compact strip")}
   }
   y+=h
  }
  if y!=1080||enabled!=(n>0){t.Fatal("negotiation",y,n)}
 }
}

func TestRelayFirst162(t *testing.T){
 p:=editorVideo()
 p.bands.force,p.bands.ink,p.bands.lead,p.bands.planar,p.bands.vertical=true,true,true,true,true
 var writers [2]relayWriter
 var first,full [2]time.Duration
 for i:=0;i<10;i++{
  for j:=0;j<2;j++{
   k:=(i+j)%2
   p.bands.fastMasks=k==1
   s:=&leadSink{start:time.Now()}
   _,err:=writers[k].bands(editorPacer{s},&videoWriter{},p)
   if err!=nil{t.Fatal(err)}
   first[k]+=s.first
   full[k]+=time.Since(s.start)
  }
 }
 t.Log("full162 mean 4Mbps first and full",first[0]/10,first[1]/10,full[0]/10,full[1]/10)
}

// Verify complete mask recovery, strict bounds and safe handling of every
// truncated prefix. The first column of either mask must be literal.
func TestRelayCompactMasks162(t *testing.T){
 const w,h=17,24
 stride:=h/8
 raw:=make([]byte,3+2*w*stride)
 raw[0],raw[1],raw[2]=1,2,3
 for i:=3;i<len(raw);i++{raw[i]=byte((i-3)/(stride*4)%4)}
 var wr inkWriter
 packed:=bytes.Clone(wr.packMasks(raw,w,h))
 if len(packed)>=len(raw){t.Fatal("compact length")}
 color:=[]byte{1,0,5,7,9,4}
 mask,rest,ok:=unpackInkMasks(append(bytes.Clone(packed),color...),w,h)
 if !ok||!bytes.Equal(raw,mask)||!bytes.Equal(color,rest){t.Fatal("compact mask equality")}
 for i:=3;i<len(packed);i++{
  if _,_,ok:=unpackInkMasks(packed[:i],w,h);ok{t.Fatal("truncated masks accepted",i)}
 }
 for _,mode:=range []byte{0,2,255}{
  broken:=bytes.Clone(packed);broken[3]=mode
  if _,_,ok:=unpackInkMasks(broken,w,h);ok{t.Fatal("bad marker accepted")}
 }
}

// Exercise the actual header and zlib path with corrupted compact mask
// markers, not merely a byte damaged at the compressed suffix.
func TestRelayMalformedInk162(t *testing.T){
 const w,h=1920,144
 src:=bytes.Repeat([]byte{246,247,248,255},w*h)
 wr:=inkWriter{planar:true,vertical:true,fastMasks:true}
 frame:=bytes.Clone(wr.encode(src,w,h,128))
 if len(frame)<11||frame[6]&32==0{t.Fatal("compact not sent")}
 dst:=make([]byte,len(src))
 if !DecodeInk(frame,dst)||!bytes.Equal(src,dst){t.Fatal("solid compact frame")}
 badFlag:=bytes.Clone(frame);badFlag[6]&^=64
 if DecodeInk(badFlag,dst){t.Fatal("compact without column flag")}
 var output bytes.Buffer
 invalid:=bytes.Clone(wr.packedMasks)
 invalid[3]=2
 output.Write(frame[:10])
 binary.BigEndian.PutUint32(output.Bytes()[6:],0x60000000|uint32(len(invalid)))
 z:=zlib.NewWriter(&output);z.Write(invalid);z.Close()
 if DecodeInk(output.Bytes(),dst){t.Fatal("invalid marker accepted")}
}
