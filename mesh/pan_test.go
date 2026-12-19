package mesh
import(
 "bytes"
 "encoding/binary"
 "image"
 "testing"
 "time"
)
func panSurface(frame int)[]byte{
 const w,h=1920,1080
 src:=image.NewRGBA(image.Rect(0,0,w,h))
 for y:=0;y<h;y++{
  k:=y+frame*48
  for x:=0;x<w;x++{
   pos:=(y*w+x)*4
   v:=byte((x/13*43+k/23*31)%128)
   c:=src.Pix[pos:pos+4]
   c[0],c[1],c[2],c[3]=245,245,245,255
   if k%23<15&&x%13<10&&(x/13*31+k%23*7+int(v))%19<9{
    c[0],c[1],c[2]=v,byte(x/10),v/2
   }
  }
 }
 return src.Pix
}
func TestRelayPanLab(t *testing.T){
 var a tileAtlas
 var out bytes.Buffer
 var png flatPNG
 ink:=inkWriter{dense:true}
 prev:=panSurface(0)
 const w,h=1920,1080
 for i:=1;i<=4;i++{
  now:=panSurface(i)
  start:=time.Now()
  if !a.scroll(&out,now,prev,w,h,86,image.Rect(0,0,w,h),w*h){t.Fatal("scroll not detected")}
  old:=time.Since(start)
  b:=out.Bytes()
  off:=6+4*int(binary.BigEndian.Uint16(b[4:]))
  off+=2+2*int(binary.BigEndian.Uint16(b[off:]))
  start=time.Now()
  for k:=3;k<len(a.pixels.Pix);k+=4{a.pixels.Pix[k]=255}
  exact:=png.encode(a.pixels,nil)
  took:=time.Since(start)
  start=time.Now()
  compact:=ink.encode(a.pixels.Pix,a.pixels.Rect.Dx(),a.pixels.Rect.Dy(),0)
  spent:=time.Since(start)
  if exact==nil||compact==nil{t.Fatal("missing sample")}
  t.Logf("pan lab %d jpeg=%d png=%d ink=%d original=%v pngTime=%v inkTime=%v",i,len(b),len(exact)+off,len(compact)+off,old,took,spent)
  prev=now
 }
}

func TestRelayPacedScroll(t *testing.T){
 simulate:=func(rtt time.Duration,kbps int,extended bool)(int,time.Duration){
  var w frameWindow
  start:=time.Unix(1000,0)
  g:=linkGuard{enabled:true,relay:true,level:2}
  next,free:=start,start
  var acks []time.Time
  var peak time.Duration
  sent:=0
  for next.Sub(start)<10*time.Second{
   for len(acks)>0&&!acks[0].After(next){
    g.observe(w.slots[w.head].sent,acks[0],960)
    w.pop(acks[0]);acks=acks[1:]
   }
   if w.blocked()||g.drain(&w){
    if !g.preview(&w)||!extended&&w.count>=6{next=acks[0];continue}
   }
   if w.count>=len(w.slots){t.Fatal("overflow")}
   if next.After(free){free=next}
   free=free.Add(960*8*time.Millisecond/time.Duration(kbps))
   peak=max(peak,free.Sub(next))
   w.push(11,960,true,next)
   acks=append(acks,free.Add(rtt))
   sent++
   next=next.Add(time.Second/30)
  }
  return sent,peak
 }
 for _,rate:=range []int{1000,128}{
  old,q1:=simulate(400*time.Millisecond,rate,false)
  now,q2:=simulate(400*time.Millisecond,rate,true)
  t.Logf("adaptive train 10s 400ms %dkbps updates %d -> %d peak serialization %v -> %v",rate,old,now,q1,q2)
  if rate==1000&&now<=old||q2>q1+10*time.Millisecond{t.Fatal("regression")}
 }
}

func TestRelayPanExact(t *testing.T){
 var a tileAtlas
 a.compact=true
 var b bytes.Buffer
 const w,h=1920,1080
 prev:=panSurface(0)
 for i:=1;i<=4;i++{
  now:=panSurface(i)
  if !a.scroll(&b,now,prev,w,h,86,image.Rect(0,0,w,h),w*h){t.Fatal("no scroll")}
  payload:=b.Bytes()
  off:=6+4*int(binary.BigEndian.Uint16(payload[4:]))
  off+=2+2*int(binary.BigEndian.Uint16(payload[off:]))
  dst:=make([]byte,len(a.pixels.Pix))
  if !DecodeInk(payload[off:],dst)||!bytes.Equal(dst,a.pixels.Pix){t.Fatal("incorrect tile RGB",len(payload))}
  t.Logf("pan lab exact step=%d bytes=%d",i,len(payload))
  prev=now
 }
}

func TestRelayPanCredit(t *testing.T){
 g:=linkGuard{enabled:true,relay:true,level:2}
 var w frameWindow
 w.push(11,3900,true,time.Now())
 w.push(11,3900,true,time.Now())
 if g.panCredit(&w){t.Fatal("cold credit")}
 w.pace.expand=true
 p:=video{panCredit:g.panCredit(&w)}
 data:=make([]byte,5121)
 copy(data,"PS")
 if !p.fitsPreview(data[:5120])||p.fitsPreview(data){t.Fatal("scroll cap")}
 data[1]='D'
 if p.fitsPreview(data[:5120]){t.Fatal("non-scroll extension")}
 w.push(11,3900,true,time.Now())
 if g.panCredit(&w){t.Fatal("queue cap")}
}
