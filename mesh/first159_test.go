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
