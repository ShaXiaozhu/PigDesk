package mesh
import(
 "bytes"
 "image"
 "image/png"
 "testing"
 "time"
)

func TestRelayFirst159(t *testing.T){
 p:=editorVideo()
 p.bands.ink=true
 p.bands.force=true
 img:=&image.RGBA{Pix:p.bands.pixels,Stride:p.width*4,Rect:image.Rect(0,0,p.width,p.height)}
 var r relayWriter
 var ink inkWriter
 var up=flatPNG{up:true}
 for _,y:=range []int{0,96,288,432,576,720,864,1008}{
  rows:=144
  if y==0{rows=96}
  if y==96{rows=192}
  b:=r.encodeBand(img,p,y,rows)
  tile:=img.SubImage(image.Rect(0,y,p.width,b.end)).(*image.RGBA)
  raw:=tile.Pix[:tile.Stride*tile.Rect.Dy()]
  st:=time.Now()
  exact:=ink.encode(raw,p.width,b.end-y,y)
  took:=time.Since(st)
  st=time.Now()
  out:=up.encode(tile,nil)
  t.Logf("strip159 row=%d kind=%d bytes=%d time=%v ink=%d %v up=%d %v",y,b.kind,len(b.data),b.finished.Sub(b.started),len(exact),took,len(out),time.Since(st))
  decoded,e:=png.Decode(bytes.NewReader(out))
  if e!=nil{t.Fatal(e)}
  dst,ok:=decoded.(*image.RGBA)
  if !ok||!bytes.Equal(dst.Pix,raw){t.Fatal("round trip",y)}
 }
}
