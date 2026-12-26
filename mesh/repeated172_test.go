package mesh

import (
 "bytes"
 "image"
 "slices"
 "testing"
 "time"
)

// Exercise all vertical bit offsets, changes to the very last pixel,
// identical rows with no deltas, and a first foreground color that
// differs from the final one. The reference is the v171 traversal.
func TestRelayRepeatedRows172(t *testing.T){
 old:=inkWriter{vertical:true,planar:true,fastMasks:true,singleRows:true}
 fast:=inkWriter{vertical:true,planar:true,fastMasks:true}
 const w,h=512,144
 for offset:=0;offset<8;offset++{
  src:=bytes.Repeat([]byte{244,244,244,255},w*h)
  for row:=offset;row<h;row++{
   layer:=byte((row-offset)/13)
   if layer%5==4{continue}
   for x:=5;x<220;x++{
    i:=(row*w+x)*4
    color:=byte(x*13+int(layer))
    copy(src[i:],[]byte{color,layer,byte(x),255})
   }
   if row%17==offset{src[((row+1)*w-1)*4]=0}
  }
  pkt:=fast.encode(src,w,h,48)
  ref:=old.encode(src,w,h,48)
  raw:=make([]byte,len(src))
  if len(pkt)<11||pkt[6]&128==0||!bytes.Equal(pkt,ref)||!DecodeInk(pkt,raw)||!bytes.Equal(raw,src){
   t.Fatal("repeated row mismatch",offset)
  }
  for _,row:=range []int{1,7,8,9,h-1}{
   at:=(row+1)*w*4-1
   src[at]=254
   if fast.encode(src,w,h,48)!=nil{t.Fatal("missed alpha",offset,row)}
   src[at]=255
  }
 }
}

func TestRelayRepeatedEncode172(t *testing.T){
 for scene,frames:=range split163Fixture(){
  var writers [2]relayWriter
  for _,r:=range []**relayWriter{&writers[0].spare,&writers[0].tail[0],&writers[0].tail[1]}{
   *r=&relayWriter{ink:inkWriter{singleRows:true}}
  }
  writers[0].ink.singleRows=true
  var imgs [2]*image.RGBA
  var second [2][]byte
  for i,p:=range frames{
   f:=p.bands
   imgs[i]=&image.RGBA{Pix:f.pixels,Stride:p.width*4,Rect:image.Rect(0,0,p.width,p.height)}
   var ref []byte
   for mode:=range writers{
    var s wireSink
    n,err:=writers[mode].bandsWithLanes(&s,&videoWriter{},p,4,4)
    if err!=nil||n!=s.payload.Len(){t.Fatal("send",err,n)}
    if mode==0{ref=s.payload.Bytes()}else if !bytes.Equal(ref,s.payload.Bytes()){t.Fatal("wire",scene,i)}
    b:=writers[mode].encodeBand(imgs[i],p,48,240)
    if b.err!=nil||b.kind!=20||b.end!=288{t.Fatal("second strip",scene,b.kind,b.err)}
    if mode==0{second[i]=bytes.Clone(b.data)}else if !bytes.Equal(second[i],b.data){t.Fatal("second wire")}
   }
   raw:=make([]byte,len(f.pixels))
   if !decodeFullCodec163(ref,raw,DecodeInk)||!bytes.Equal(raw,f.pixels){t.Fatal("full pixels",scene,i)}
  }
  // Measure the first large strip after the 48-row lead, through
  // classification and compression. Alternate modes and source frames.
  const reps=24
  var elapsed [2][]int64
  for pass:=0;pass<9;pass++{
   for j:=0;j<2;j++{
    mode:=(pass+j)%2
    var b encodedBand
    start:=time.Now()
    for k:=0;k<reps;k++{
     i:=(pass+k)%2
     b=writers[mode].encodeBand(imgs[i],frames[i],48,240)
    }
    elapsed[mode]=append(elapsed[mode],time.Since(start).Microseconds()/reps)
    if b.err!=nil||b.kind!=20||!bytes.Equal(b.data,second[(pass+reps-1)%2]){t.Fatal("reuse",mode,pass)}
   }
  }
  slices.Sort(elapsed[0]);slices.Sort(elapsed[1])
  t.Logf("rows172 scene=%s 1080p second240 encode medianUs v171=%d folded=%d fullWireEqual=true pixelExact=true",split163Scenes[scene],elapsed[0][4],elapsed[1][4])
 }
}
