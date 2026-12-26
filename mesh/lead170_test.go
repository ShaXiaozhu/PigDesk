package mesh

import (
 "bytes"
 "image"
 "slices"
 "testing"
 "time"
)

func TestRelayLeadRows170(t *testing.T){
 ref:=inkWriter{fastMasks:true,scalarLead:true}
 fast:=inkWriter{fastMasks:true}
 // Exercise compact foreground offsets, mixed groups, opaque black as
 // the first color, partial rows in the fallback, and scratch reuse.
 for _,w:=range []int{1920,1366,512,1920}{
  const h=48
  src:=make([]byte,w*h*4)
  for i:=0;i<w*h;i++{
   color:=byte(i/16%7)
   if i%32>=16{color=byte(i/2%7)}
   if i%64>=56{color=byte(i%7)}
   if i%31<8&&i>=8{color=9}
   copy(src[4*i:],[]byte{color,2*color,3*color,255})
  }
  _,ok,heavy:=inkBackground(src)
  if !ok||heavy{t.Fatal("mixed fixture",w)}
  old:=ref.encode(src,w,h,0)
  pkt:=fast.encode(src,w,h,0)
  raw:=make([]byte,len(src))
  if len(pkt)==0||!bytes.Equal(old,pkt)||!DecodeInk(pkt,raw)||!bytes.Equal(raw,src){
   t.Fatal("wire or pixel mismatch",w)
  }
  for _,at:=range []int{3,7,31,63,len(src)-1}{
   src[at]=254
   if fast.encode(src,w,h,0)!=nil{t.Fatal("non-opaque pixel",w,at)}
   src[at]=255
  }
 }
}

func TestRelayLeadEncode170(t *testing.T){
 for scene,frames:=range split163Fixture(){
  var writers [2]relayWriter
  writers[0].ink.scalarLead=true
  var imgs [2]*image.RGBA
  var reference [2][]byte
  for i,p:=range frames{
   f:=p.bands
   imgs[i]=&image.RGBA{Pix:f.pixels,Stride:p.width*4,Rect:image.Rect(0,0,p.width,p.height)}
   var first []byte
   for mode:=range writers{
    var s wireSink
    f.encode=0
    n,err:=writers[mode].bandsWithLanes(&s,&videoWriter{},p,4,4)
    if err!=nil||n!=s.payload.Len(){t.Fatal("full send",n,err)}
    if mode==0{first=s.payload.Bytes()}else if !bytes.Equal(first,s.payload.Bytes()){t.Fatal("full wire",scene,i)}
   }
   raw:=make([]byte,len(f.pixels))
   if !decodeFullCodec163(first,raw,DecodeInk)||!bytes.Equal(raw,f.pixels){t.Fatal("full pixels",scene,i)}
   b:=writers[0].encodeBand(imgs[i],p,0,48)
   if b.err!=nil||b.kind!=20||b.end!=48{t.Fatal("lead",b.kind,b.err,b.end)}
   reference[i]=bytes.Clone(b.data)
  }
  // Measure production first-strip encoding including classification
  // and compression. Alternate order and pixel patterns. Batch calls
  // to reduce timer noise and omit byte comparisons from the timing.
  var elapsed [2][]int64
  const reps=64
  for pass:=0;pass<9;pass++{
   for j:=0;j<2;j++{
    mode:=(pass+j)%2
    var b encodedBand
    start:=time.Now()
    for k:=0;k<reps;k++{
     i:=(pass+k)%2
     b=writers[mode].encodeBand(imgs[i],frames[i],0,48)
    }
    elapsed[mode]=append(elapsed[mode],time.Since(start).Microseconds()/reps)
    if b.err!=nil||b.kind!=20||!bytes.Equal(b.data,reference[(pass+reps-1)%2]){t.Fatal("lead wire",mode,pass)}
   }
  }
  slices.Sort(elapsed[0])
  slices.Sort(elapsed[1])
  t.Logf("lead170 scene=%s 1080p first48 encode medianUs v169=%d grouped=%d wireEqual=true pixelExact=true",split163Scenes[scene],elapsed[0][4],elapsed[1][4])
 }
}
