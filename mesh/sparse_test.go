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
