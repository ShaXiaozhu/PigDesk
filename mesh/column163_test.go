package mesh

import(
 "bytes"
 "encoding/binary"
 "math/rand"
 "testing"
 "time"
)

// Original v162 column loop, retained only as an independent oracle.
func baselineColumn162(b,src []byte,w,h int,bg uint32)([]byte,bool){
 n:=w*h
 mask:=(n+7)/8
 var r,g,blue byte
 bit:=0
 for j:=0;j<n;j++{
  p:=src[j*4:][:4]
  if p[3]!=255{return nil,false}
  index:=bit
  bit+=h
  if bit>=n{bit-=n-1}
  if binary.LittleEndian.Uint32(p)==bg{
   b[3+index/8]|=1<<uint(index%8)
   continue
  }
  if p[0]!=r||p[1]!=g||p[2]!=blue{
   b[3+mask+index/8]|=1<<uint(index%8)
   b=append(b,p[0]-r,p[1]-g,p[2]-blue)
   r,g,blue=p[0],p[1],p[2]
  }
 }
 return b,true
}
func baselineDecode162(masks,colors,dst []byte,w,h int)bool{
 mask:=(w*h+7)/8
 bg:=uint32(masks[0])|uint32(masks[1])<<8|uint32(masks[2])<<16|0xff000000
 rgb:=uint32(0xff000000)
 var r,g,b byte
 used,bit:=0,0
 for i:=0;i<w*h;i++{
  index:=bit
  bit+=h
  if bit>=w*h{bit-=w*h-1}
  p:=dst[i*4:][:4]
  if masks[3+index/8]&(1<<uint(index%8))!=0{
   binary.LittleEndian.PutUint32(p,bg)
   continue
  }
  if masks[3+mask+index/8]&(1<<uint(index%8))!=0{
   if used+3>len(colors){return false}
   r+=colors[used];g+=colors[used+1];b+=colors[used+2]
   used+=3
   rgb=uint32(r)|uint32(g)<<8|uint32(b)<<16|0xff000000
  }
  binary.LittleEndian.PutUint32(p,rgb)
 }
 return used==len(colors)
}

func TestAlignedInk163(t *testing.T){
 bg:=uint32(0xffa1b2c3)
 rng:=rand.New(rand.NewSource(163))
 for _,dims:=range [][2]int{{2,8},{7,8},{13,120},{171,64},{1920,144},{3840,16}}{
  w,h:=dims[0],dims[1]
  n:=w*h
  start:=3+n/4
  src:=make([]byte,n*4)
  c:=uint32(0xff000000)
  for i:=0;i<n;i++{
   switch rng.Intn(5){
   case 0:c=bg
   case 1:c=uint32(rng.Intn(0x1000000))|0xff000000
   case 2:c=0xff000000
   }
   binary.LittleEndian.PutUint32(src[i*4:],c)
  }
  var raw [2][]byte
  for k:=range raw{
   raw[k]=make([]byte,start,start+3*n)
   raw[k][0],raw[k][1],raw[k][2]=byte(bg),byte(bg>>8),byte(bg>>16)
  }
  old,ok:=baselineColumn162(raw[0],src,w,h,bg)
  if !ok{t.Fatal("baseline")}
  got,ok:=columnInk(raw[1],src,w,h,bg)
  if !ok||!bytes.Equal(old,got){t.Fatal("wire mismatch",dims)}
  dst:=make([]byte,len(src))
  if !decodeColumnInk(got[:start],got[start:],dst,w,h)||!bytes.Equal(dst,src){t.Fatal("pixels",dims)}
  if len(got)>start&&decodeColumnInk(got[:start],got[start:len(got)-1],dst,w,h){t.Fatal("truncated colors",dims)}
  if decodeColumnInk(got[:start],append(got[start:],1,2,3),dst,w,h){t.Fatal("extra colors",dims)}
  // Transparent samples must never bypass opacity validation, including
  // the case where the sampled background itself is transparent.
  src[3]=0
  clear(raw[1])
  if _,ok:=columnInk(raw[1],src,w,h,bg);ok{t.Fatal("alpha accepted",dims)}
  if _,ok:=columnInk(raw[1],src,w,h,binary.LittleEndian.Uint32(src));ok{t.Fatal("alpha background accepted",dims)}
 }
}

// Compare raw mask and RGBA work alone using production synthetic editor
// pixels. Reuse destination storage; report timings rather than a
// flaky wall-clock assertion on shared CI machines.
func TestColumnWork163(t *testing.T){
 const w,h=1920,144
 image:=editorFixture()
 src:=image.Pix[432*w*4:576*w*4]
 bg,ok:=inkBackground(src)
 if !ok{t.Fatal("background")}
 n:=w*h
 start:=3+n/4
 b:=make([]byte,start,start+3*n)
 dst:=make([]byte,n*4)
 var enc,dec [2]time.Duration
 for i:=0;i<22;i++{
  for j:=0;j<2;j++{
   k:=(i+j)%2
   clear(b)
   b[0],b[1],b[2]=byte(bg),byte(bg>>8),byte(bg>>16)
   st:=time.Now()
   var data []byte
   if k==0{data,ok=baselineColumn162(b,src,w,h,bg)}else{data,ok=columnInk(b,src,w,h,bg)}
   elapsed:=time.Since(st)
   if !ok{t.Fatal("encode")}
   st=time.Now()
   if k==0{ok=baselineDecode162(data[:start],data[start:],dst,w,h)}else{ok=decodeColumnInk(data[:start],data[start:],dst,w,h)}
   delay:=time.Since(st)
   if !ok||!bytes.Equal(src,dst){t.Fatal("decode")}
   if i>=2{enc[k]+=elapsed;dec[k]+=delay}
  }
 }
 t.Logf("column163 mean encode old=%v new=%v decode old=%v new=%v",enc[0]/20,enc[1]/20,dec[0]/20,dec[1]/20)
}

// The reusable inflater/mask buffers must produce the same exact pixels
// after truncated, invalid and different-sized inputs from other sessions.
func TestInkDecodeScratch163(t *testing.T){
 const w,h=128,64
 exact:=bytes.Repeat([]byte{8,20,30,255},w*h)
 for x:=0;x<w;x+=5{
  for y:=0;y<h;y++{
   i:=(y*w+x)*4
   exact[i]=byte(x+y)
   exact[i+1]=byte(x)
  }
 }
 wr:=inkWriter{planar:true,vertical:true,fastMasks:true}
 valid:=bytes.Clone(wr.encode(exact,w,h,128))
 if len(valid)<11{t.Fatal("test sample")}
 broken:=bytes.Clone(valid)
 broken[10]=0
 t.Run("concurrent",func(t *testing.T){
  for i:=0;i<5;i++{
   t.Run("parallel",func(t *testing.T){
    t.Parallel()
    dst:=make([]byte,len(exact))
    for j:=0;j<12;j++{
     if DecodeInk(broken,dst)||DecodeInk(valid[:len(valid)-1],dst){t.Fatal("malformed")}
     if !DecodeInk(valid,dst)||!bytes.Equal(exact,dst){t.Fatal("decode after malformed")}
    }
   })
  }
 })
 dst:=make([]byte,len(exact))
 t.Logf("decode163 reusable scratch allocs per strip %.2f",testing.AllocsPerRun(10,func(){if !DecodeInk(valid,dst){panic("decode")}}))
}
