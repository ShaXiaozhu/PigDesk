package mesh

import(
 "bytes"
 "image"
 "math/rand"
 "sort"
 "testing"
 "time"
)

// Test-only candidate: once we have a horizontal bound from another row,
// compare its whole outside prefix/suffix before visiting individual MCUs.
// No equality inference from samples, hashes or the contents of a single pixel.
func damageRows163(a,b []byte,w,h int)image.Rectangle{
 full:=image.Rect(0,0,w,h)
 if w<=0||h<=0||len(a)!=w*h*4||len(b)!=len(a){return full}
 stride:=4*w
 same:=func(y int)bool{return bytes.Equal(a[y*stride:(y+1)*stride],b[y*stride:(y+1)*stride])}
 top,bottom:=0,h
 for top<h&&same(top){top++}
 if top==h{return image.Rectangle{}}
 for bottom>top&&same(bottom-1){bottom--}
 left,right:=w,0
 for y:=top;y<bottom;y++{
  off:=y*stride
  // A full-row scan is unnecessary once the prefix/suffix are known.
  // The initial row already contains a difference.
  if left>0&&(left==w||!bytes.Equal(a[off:off+left*4],b[off:off+left*4])){
   for x:=0;x<left;x+=16{
    i,j:=off+x*4,off+min(w,x+16)*4
    if !bytes.Equal(a[i:j],b[i:j]){left=x;break}
   }
  }
  if right<w&&(right==0||!bytes.Equal(a[off+right*4:off+stride],b[off+right*4:off+stride])){
   for x:=(w-1)&^15;x>=right;x-=16{
    i,j:=off+x*4,off+min(w,x+16)*4
    if !bytes.Equal(a[i:j],b[i:j]){right=min(x+16,w);break}
   }
  }
  if left==0&&right==w{break}
 }
 return image.Rect(left,top&^15,right,min(h,(bottom+15)&^15))
}

// Independent scalar oracle: scan each RGBA pixel, then align the exact
// bounding rectangle. Covers partial edge blocks and alpha-only damage.
func damageOracle163(a,b []byte,w,h int)image.Rectangle{
 full:=image.Rect(0,0,w,h)
 if w<=0||h<=0||len(a)!=w*h*4||len(b)!=len(a){return full}
 left,top,right,bottom:=w,h,0,0
 for y:=0;y<h;y++{
  for x:=0;x<w;x++{
   i:=(y*w+x)*4
   if bytes.Equal(a[i:i+4],b[i:i+4]){continue}
   left=min(left,x);right=max(right,x+1);top=min(top,y);bottom=max(bottom,y+1)
  }
 }
 if bottom==0{return image.Rectangle{}}
 return image.Rect(left&^15,top&^15,min(w,(right+15)&^15),min(h,(bottom+15)&^15))
}

func TestDamageRowsExact163(t *testing.T){
 rng:=rand.New(rand.NewSource(163))
 for _,size:=range [][2]int{{1,1},{2,17},{15,31},{16,16},{17,33},{47,48},{129,95},{1919,1079}}{
  w,h:=size[0],size[1]
  a:=make([]byte,w*h*4)
  rng.Read(a)
  b:=bytes.Clone(a)
  rounds:=120
  if w>1024{rounds=12}
  for n:=0;n<rounds;n++{
   copy(b,a)
   // randomized sparse/dense changes and long narrow stripes, including
   // the first and last pixel and arbitrary alpha values.
   switch n%5{
   case 0:
   case 1:
    for i:=0;i<rng.Intn(200)+1;i++{k:=rng.Intn(len(b));b[k]^=byte(1+rng.Intn(255))}
   case 2:
    x:=rng.Intn(w);for y:=0;y<h;y++{b[(y*w+x)*4+3]^=1}
   case 3:
    b[0]^=1;b[len(b)-1]^=1
   case 4:
    rng.Read(b)
   }
   want:=damageOracle163(a,b,w,h)
   if before,after:=damage(a,b,w,h),damageRows163(a,b,w,h);before!=want||after!=want{
    t.Fatalf("size=%v round=%d before=%v after=%v scalar=%v",size,n,before,after,want)
   }
  }
 }
 if damageRows163(nil,[]byte{1},2,3)!=image.Rect(0,0,2,3){t.Fatal("invalid lengths")}
}

// Aggregate paired timing intervals on the same runner; excludes capture,
// compression, network and panel. Both algorithms examine the same exact
// surfaces and every resulting bounding box must match the scalar oracle.
func TestDamageRowsAB163(t *testing.T){
 const w,h=1920,1080
 base:=make([]byte,w*h*4)
 rng:=rand.New(rand.NewSource(163))
 rng.Read(base)
 scenes:=[]struct{name string; rects []image.Rectangle}{
  {"static",nil},
  {"full-change",[]image.Rectangle{image.Rect(0,0,w,h)}},
  {"scroll-content",[]image.Rectangle{image.Rect(320,120,1600,980)}},
  {"vertical-split",[]image.Rectangle{image.Rect(956,0,964,h)}},
  {"window-switch",[]image.Rectangle{image.Rect(480,240,1440,840)}},
  {"sparse-edges",[]image.Rectangle{image.Rect(205,120,218,124),image.Rect(1730,981,1740,990)}},
 }
 funcs:=[]func([]byte,[]byte,int,int)image.Rectangle{damage,damageRows163}
 const blocks=7
 for _,scene:=range scenes{
  reps:=50
  if scene.name=="full-change"{reps=1000000} // sub-microsecond dense case: aggregate above coarse CI clocks
  now:=bytes.Clone(base)
  for _,r:=range scene.rects{for y:=r.Min.Y;y<r.Max.Y;y++{for x:=r.Min.X;x<r.Max.X;x++{now[(y*w+x)*4+2]^=255}}}
  want:=damageOracle163(base,now,w,h)
  var sums [2][]int64
  for _,fn:=range funcs{if fn(base,now,w,h)!=want{t.Fatal(scene.name,"initial mismatch")}}
  for i:=0;i<blocks;i++{
   for j:=0;j<2;j++{
    k:=(i+j)%2
    start:=time.Now()
    for n:=0;n<reps;n++{
     if funcs[k](base,now,w,h)!=want{t.Fatal(scene.name,"damage mismatch")}
    }
    ns:=time.Since(start).Nanoseconds()
    if ns<=0{t.Fatal("invalid aggregate clock")}
    sums[k]=append(sums[k],ns)
   }
  }
  for k:=range sums{sort.Slice(sums[k],func(i,j int)bool{return sums[k][i]<sums[k][j]})}
  t.Logf("damage163 case=%s bounds=%v exact=true reps=%d baselineBlocksNs=%v candidateBlocksNs=%v medianPerFrameNs=%d/%d slowestBlockPerFrameNs=%d/%d",scene.name,want,reps,sums[0],sums[1],sums[0][blocks/2]/int64(reps),sums[1][blocks/2]/int64(reps),sums[0][blocks-1]/int64(reps),sums[1][blocks-1]/int64(reps))
 }
}
