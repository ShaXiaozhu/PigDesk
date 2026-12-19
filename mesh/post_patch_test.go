package mesh

import (
 "encoding/binary"
 "image"
 "testing"
)

func TestRelayPostPatch(t *testing.T){
 if touchedBands(1080,144,288)!=2||touchedBands(1080,128,160)!=3||
    touchedBands(769,768,769)!=64||touchedBands(1080,1050,1080)!=128||
    touchedBands(1080,-1,12)!=0xffff{t.Fatal("damage mask")}
 p:=editorVideo()
 p.bands.prior=append([]byte(nil),p.bands.pixels...)
 p.bands.reuse=true
 p.bands.narrow=true
 p.bands.dirty=touchedBands(1080,128,160)
 img:=&image.RGBA{Pix:p.bands.pixels,Stride:1920*4,Rect:image.Rect(0,0,1920,1080)}
 var r relayWriter
 for i:=0;i<8;i++{
  b:=r.encodeBand(img,p,i*144,144)
  if (b.kind==15)!=(i>=2){t.Fatal("incorrect reference",i,b.kind)}
 }
 // A change in an otherwise eligible band must still be detected.
 p.bands.pixels[1920*4*450]^=15
 if r.encodeBand(img,p,432,144).kind==15{t.Fatal("missed new pixel")}
 p.bands.force=true
 sink:=&wireSink{}
 if _,err:=r.bands(sink,&videoWriter{},p);err!=nil{t.Fatal(err)}
 for sink.payload.Len()>0{
  h:=binary.BigEndian.Uint32(sink.payload.Next(4))
  if h>>24==15||h>>24==17{t.Fatal("forced refresh used a reference")}
  sink.payload.Next(int(h&0xffffff))
 }
}
