package mesh

import (
 "bytes"
 "image/png"
 "testing"
)
func TestRelaySparse(t *testing.T){
 p:=editorVideo()
 img:=editorFixture()
 old:=append([]byte(nil),img.Pix...)
 // Several columns across every strip, more than 512 changed tiles.
 for y:=0;y<p.height;y++{
  for x:=0;x<p.width;x+=64{img.Pix[(y*p.width+x)*4]^=64}
 }
 p.bands=&bandFrame{prior:old,pixels:img.Pix,reuse:true}
 var r relayWriter
 before,e:=r.bands(&wireSink{},&videoWriter{},p)
 if e!=nil{t.Fatal(e)}
 p.bands.sparse=true
 after,e:=r.bands(&wireSink{},&videoWriter{},p)
 if e!=nil||after>=before{t.Fatal(before,after,e)}
 t.Logf("1080p exact sparse edits bytes before=%d after=%d",before,after)
 masks:=0
 for y:=0;y<p.height;y+=144{
  b:=r.encodeBand(img,p,y,144)
  if b.kind!=18{continue}
  masks++
  tile,e:=png.Decode(bytes.NewReader(b.data[2:]))
  if e!=nil{t.Fatal(e)}
  for j:=0;j<b.end-y;j++{for x:=0;x<p.width;x++{
   i:=((j+y)*p.width+x)*4
   r,g,b,a:=tile.At(x,j).RGBA()
   if a==0&&bytes.Equal(img.Pix[i:i+4],old[i:i+4]){continue}
   if a!=65535||byte(r>>8)!=img.Pix[i]||byte(g>>8)!=img.Pix[i+1]||byte(b>>8)!=img.Pix[i+2]{t.Fatal("pixel",x,y+j)}
  }}
 }
 if masks==0{t.Fatal("no mask")}
 p.bands.dirty=0xffff
 if r.encodeBand(img,p,0,144).kind==18{t.Fatal("dirty reference")}
 p.bands.dirty=0;p.bands.force=true
 if r.encodeBand(img,p,0,144).kind==18{t.Fatal("forced refresh")}
}

func TestRelaySuperseded(t *testing.T){
 p:=editorVideo()
 p.bands.force=true
 restored:=0
 var sink wireSink
 // Simulate a new input after the first actual write, independently of
 // how many opportunities the sender has to observe it.
 p.bands.stale=func()bool{return sink.calls>0}
 p.bands.rollback=func(){restored++}
 var writer relayWriter
 size,e:=writer.bands(&sink,&videoWriter{},p)
 if e!=nil||!p.bands.aborted||restored!=1||size<4||sink.payload.Len()!=size+5||!bytes.Equal(sink.payload.Bytes()[size:],[]byte{19,0,0,1,1}){t.Fatal(size,restored,e)}
 t.Logf("superseded frame stopped at %d bytes",size)
 // A sender without a recoverable capture must finish, never abandon pixels.
 p.bands.rollback=nil;p.bands.aborted=false;p.bands.stale=func()bool{return true}
 if n,e:=writer.bands(&wireSink{},&videoWriter{},p);e!=nil||n<=size||p.bands.aborted{t.Fatal("incomplete",e)}
}
