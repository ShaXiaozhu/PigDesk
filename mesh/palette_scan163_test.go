package mesh

import (
 "bytes"
 "compress/zlib"
 "image"
 "image/jpeg"
 "runtime"
 "sort"
 "testing"
 "time"
)

// Test-only snapshot of the immediately preceding standard-band encoder.
// The prepared classifier must produce exactly the same bytes, including
// JPEG fallbacks and the legacy PNG size policy; it must not trade quality
// for speed or pick a different wire encoding.
func(r *relayWriter)standardBandRepeatedPalette163(img *image.RGBA,p video,y,rows int)encodedBand{
  end:=min(p.height,y+rows)
  if p.height-end<16{end=p.height}
  start:=time.Now()
  r.jpeg.Reset()
  r.jpeg.Write([]byte{byte(y>>8),byte(y)})
  strip:=img.SubImage(image.Rect(0,y,p.width,end)).(*image.RGBA)
  // The previous capture stays pinned until all workers have joined.
  // Compare every raw byte, including edge rows, before referencing it.
  if p.bands.reuse&&!p.bands.force&&p.bands.dirty&(1<<uint(y/rows))==0&&len(p.bands.prior)==len(img.Pix){
   h:=end-y
   now,prior:=img.Pix[y*img.Stride:end*img.Stride],p.bands.prior[y*img.Stride:end*img.Stride]
   if bytes.Equal(now,prior){
    return encodedBand{end:end,kind:15,data:[]byte{byte(y>>8),byte(y),byte(h>>8),byte(h)},started:start,finished:time.Now()}
   }
   // Narrow changes in otherwise static strips do not justify sending
   // the whole width. Only exact RGB is allowed for these replacements.
   if p.bands.narrow{
    d:=damage(now,prior,p.width,h)
    if !d.Empty()&&d.Dx()*4<=p.width{
     x:=min(d.Min.X,p.width-2)
     tile:=img.SubImage(image.Rect(x,y,d.Max.X,end)).(*image.RGBA)
     data:=r.flat.encode(tile,[]byte{byte(y>>8),byte(y),byte(x>>8),byte(x)})
     if data!=nil&&len(data)<=8192{
      return encodedBand{end:end,kind:17,data:data,started:start,finished:time.Now()}
     }
    }
   }
  }
  // Text over gradients often compresses better after horizontal
  // prediction. Short-circuit only for compact, exact RGB results.
  // Avoid speculative JPEG, palette and RGB workers in this case.
  var predicted []byte
  if p.screenPNG&&flatScreen(strip)&&smoothSteps(strip){
   r.predict.sub=true
   predicted=r.predict.encode(strip,[]byte{byte(y>>8),byte(y)})
   if predicted!=nil&&len(predicted)*8<=p.width*(end-y){
    return encodedBand{end:end,kind:12,data:predicted,started:start,finished:time.Now()}
   }
  }
  // On multi-colour text a compact exact result can finish before
  // a full JPEG plus a second PNG. Keep the palette path for icons.
  var tried []byte
  if p.screenPNG&&predicted==nil&&flatScreen(strip)&&r.lossless.exactPalette(strip)==nil{
   tried=r.flat.encode(strip,[]byte{byte(y>>8),byte(y)})
   if tried!=nil&&len(tried)*10<=p.width*(end-y){
    return encodedBand{end:end,kind:12,data:tried,started:start,finished:time.Now()}
   }
  }
  // Race read-only encoders, never two frames. Each candidate must
  // finish before the capture buffer can be reused, including on error.
  var candidate,flat chan []byte
  if p.screenPNG&&runtime.GOMAXPROCS(0)>1&&flatScreen(strip){
   if tried==nil&&y!=0&&runtime.GOMAXPROCS(0)>=4{
    flat=make(chan []byte,1)
    go func(){flat<-r.flat.encode(strip,[]byte{byte(y>>8),byte(y)})}()
   }
   candidate=make(chan []byte,1)
   go func(y int){
    candidate<-r.lossless.smaller(strip,[]byte{byte(y>>8),byte(y)},2097152)
   }(y)
  }
  err:=jpeg.Encode(&r.jpeg,strip,&jpeg.Options{Quality:p.quality})
  if err!=nil{
   if candidate!=nil{<-candidate}
   if flat!=nil{<-flat}
   return encodedBand{end:end,err:err}
  }
  kind,data:=r.pack(12,r.jpeg.Bytes())
  var better []byte
  if candidate!=nil{
   better=<-candidate
   // In parallel mode only the JPEG worker knows the final packed size.
   // Retry the original RGB path if palette overhead would displace a
   // previously lossless band.
   if r.lossless.indexed&&len(better)*100>len(data)*94{
    better=r.lossless.originalPNG(strip,r.jpeg.Bytes()[:2],len(data))
   }
  }else if p.screenPNG&&runtime.GOMAXPROCS(0)==1{
   better=r.lossless.smaller(strip,r.jpeg.Bytes()[:2],len(data))
  }
  if better!=nil&&len(better)*100<=len(data)*94{
   kind,data=12,better
  }
  var raw []byte
  if tried!=nil{raw=tried}else if flat!=nil{raw=<-flat}else if y!=0&&p.screenPNG&&!r.lossless.indexed&&flatScreen(strip){
   raw=r.flat.encode(strip,r.jpeg.Bytes()[:2])
  }
  if raw!=nil&&len(raw)*100<=len(data)*94{
   kind,data=12,raw
  }else if raw!=nil&&!r.lossless.indexed&&(kind!=12||data[2]!=0x89){
   // Deflate levels are not monotonic. Never displace a lossless
   // v147 result with JPEG just because a denser search missed it.
   if r.legacy.z==nil{r.legacy.z,_=zlib.NewWriterLevel(&r.legacy.out,3)}
   prev:=r.legacy.encode(strip,r.jpeg.Bytes()[:2])
   if prev!=nil&&len(prev)*100<=len(data)*94{kind,data=12,prev}
  }
  if predicted!=nil&&len(predicted)<len(data){kind,data=12,predicted}
  return encodedBand{end:end,kind:kind,data:data,started:start,finished:time.Now()}
}


// Sparse text shapes and repeated run colors force the exact indexed
// path (no smooth gradient). Native 1080p, with an optional late palette
// overflow at the final row of each strip. Pixel count is never reduced.
func paletteScanFixture163(overflow bool)*image.RGBA{
 const w,h,rows=1920,1080,144
 img:=image.NewRGBA(image.Rect(0,0,w,h))
 for y:=0;y<h;y++{
  for x:=0;x<w;x++{
   c:=byte(((x/19)*7+(y/3)*11+(x/43)*(y/7))&15)
   v:=(y*w+x)*4
   img.Pix[v],img.Pix[v+1],img.Pix[v+2],img.Pix[v+3]=byte(c*16),byte(255-c*16),byte(((c*7)&15)*16),255
   if overflow&&(y%rows==rows-1||y==h-1)&&x<257{
    img.Pix[v],img.Pix[v+1],img.Pix[v+2]=byte(x),byte(x>>8),9
   }
  }
 }
 return img
}

// Exercise eager-success, eager-failure, unchecked, and tiny-limit cases.
// The retained palette is scoped to a single call on the same pinned
// strip. The odd offsets below catch accidental stride/prefix changes.
func TestRelayPreparedPalette163(t *testing.T){
 var before,after screenPNG
 for _,n:=range []int{2,16,256,257,1}{
  img:=image.NewRGBA(image.Rect(0,0,325,60)).SubImage(image.Rect(3,2,322,53)).(*image.RGBA)
  for y:=0;y<img.Rect.Dy();y++{
   row:=img.Pix[y*img.Stride:][:4*img.Rect.Dx()]
   for x:=0;x<img.Rect.Dx();x++{
    c:=0
    if y==img.Rect.Dy()-1{c=x%n}
    i:=4*x
    row[i],row[i+1],row[i+2],row[i+3]=byte(c),byte(c>>8),byte(255-c),255
   }
  }
  if !flatScreen(img){t.Fatal("test should enter flat path",n)}
  for _,limit:=range []int{128,256,1<<20}{
   before.exactPalette(img)
   want:=bytes.Clone(before.smaller(img,[]byte{3,4},limit))
   wantIndex:=before.indexed
   if limit==1<<20&&len(want)==0{t.Fatal("missing test packet",n)}
   for _,ready:=range []bool{true,false}{
    var idx *image.Paletted
    if ready{idx=after.exactPalette(img);if (idx!=nil)!=(n<=256){t.Fatal("incorrect palette",n)}}
    actual:=after.smallerPrepared(img,[]byte{3,4},limit,true,ready,idx)
    if !bytes.Equal(want,actual)||wantIndex!=after.indexed{t.Fatal("changed bytes or selection",n,limit,ready)}
   }
  }
 }
}

// Compare the actual standard-strip fallback across every native 1080p
// strip, including complete PNG/JPEG output bytes. Test both single-core
// and parallel-candidate execution; none of this is network/display time.
func TestRelayPaletteScan163(t *testing.T){
 scenes:=[]*image.RGBA{paletteScanFixture163(false),paletteScanFixture163(true),editorFixture()}
 const rows=144
 encoders:=[2]func(*relayWriter,*image.RGBA,video,int,int)encodedBand{(*relayWriter).standardBandRepeatedPalette163,(*relayWriter).standardBand}
 oldP:=runtime.GOMAXPROCS(0)
 defer runtime.GOMAXPROCS(oldP)
 for _,procs:=range []int{1,max(4,oldP)}{
  runtime.GOMAXPROCS(procs)
  for si,img:=range scenes{
   p:=video{profile:profile{quality:86},width:1920,height:1080,bands:&bandFrame{pixels:img.Pix,force:true},screenPNG:true}
   var writers [2]relayWriter
   var total int
   for y:=0;y<p.height;{
    baseline:=encoders[0](&writers[0],img,p,y,rows)
    candidate:=encoders[1](&writers[1],img,p,y,rows)
    if baseline.err!=nil||candidate.err!=nil||baseline.end!=candidate.end||baseline.end<=y||baseline.kind!=candidate.kind||!bytes.Equal(baseline.data,candidate.data){
     t.Fatal("standard encoder changed wire bytes",si,procs,y,baseline.kind,candidate.kind,baseline.err,candidate.err)
    }
    total+=len(baseline.data)
    y=baseline.end
   }
   t.Logf("palette163 full native 1080p wireIdentical=true scene=%d procs=%d bytes=%d",si,procs,total)
  }
 }
 runtime.GOMAXPROCS(oldP)
 // Same runner, same warmed buffers, alternating runs; aggregate time
 // before division so Windows coarse timer granularity is not inflated.
 for si,img:=range scenes[:2]{
  p:=video{profile:profile{quality:86},width:1920,height:1080,bands:&bandFrame{pixels:img.Pix,force:true},screenPNG:true}
  var writers [2]relayWriter
  run:=func(k int)int{
   total:=0
   for y:=0;y<p.height;{
    b:=encoders[k](&writers[k],img,p,y,rows)
    if b.err!=nil||b.end<=y{t.Fatal("encoding failed",b.err)}
    total+=len(b.data);y=b.end
   }
   return total
  }
  expected:=run(0)
  if run(1)!=expected{t.Fatal("warmup size mismatch",si)}
  const blocks,reps=5,3
  var timing [2][]int64
  for i:=0;i<blocks;i++{
   for j:=0;j<2;j++{
    k:=(i+j)%2
    start:=time.Now()
    for n:=0;n<reps;n++{if run(k)!=expected{t.Fatal("changed size during timing",si,k)}}
    timing[k]=append(timing[k],time.Since(start).Microseconds())
   }
  }
  for k:=range timing{sort.Slice(timing[k],func(i,j int)bool{return timing[k][i]<timing[k][j]})}
  t.Logf("palette163 full native 1080p standard fallback only scene=%d bytes=%d reps=%d baselineBlocksUs=%v preparedBlocksUs=%v baselineMedianUs=%d preparedMedianUs=%d",si,expected,reps,timing[0],timing[1],timing[0][blocks/2]/reps,timing[1][blocks/2]/reps)
  // AllocsPerRun itself sets GOMAXPROCS=1; establish the comparison
  // size in that mode, since candidates may use a different policy.
  runtime.GOMAXPROCS(1)
  serialSize:=run(0)
  if run(1)!=serialSize{t.Fatal("serial warmup size mismatch",si)}
  for k:=range encoders{
   t.Logf("palette163 scene=%d mode=%d serialAllocsPerFrame=%.2f",si,k,testing.AllocsPerRun(3,func(){if run(k)!=serialSize{t.Fatal("alloc trial size")}}))
  }
  runtime.GOMAXPROCS(oldP)
 }
}
