package mesh

import(
 "bytes"
 "context"
 "encoding/binary"
 "image"
 "image/jpeg"
 "net/netip"
 "testing"
 "time"

 "tailscale.com/ipn/ipnstate"
 "tailscale.com/tailcfg"
)

func TestSelectedPath(t *testing.T){
 n:=&Node{epoch:5,info:Info{Selected:"pc"}}
 called:=make(chan bool,4)
 done:=make(chan struct{})
 ping:=func(ctx context.Context,ip netip.Addr,typ tailcfg.PingType)(*ipnstate.PingResult,error){
  called<-ip.String()=="100.64.0.2"&&typ==tailcfg.PingDisco
  <-ctx.Done()
  close(done)
  return &ipnstate.PingResult{LatencySeconds:0.5},nil
 }
 ctx:=context.Background()
 addr:="100.64.0.2:32118"
 n.startPath(ctx,"192.168.1.1:32118","pc",5,ping)()
 n.startPath(ctx,addr,"pc",4,ping)()
 n.startPath(ctx,addr,"other",5,ping)()
 if n.pathSeq!=0{t.Fatal("invalid path")}
 stop:=n.startPath(ctx,addr,"pc",5,ping)
 select{case ok:=<-called:if !ok{t.Fatal("wrong target")};case <-time.After(time.Second):t.Fatal("no probe")}
 stop()
 select{case <-done:case <-time.After(time.Second):t.Fatal("probe leaked")}
 if pathInterval(false,0)!=time.Second||pathInterval(false,30)!=20*time.Second||pathInterval(true,0)!=15*time.Second{t.Fatal("cadence")}
}

func TestRelayPathCommandOwner163(t *testing.T) {
 current := make(chan int, 1)
 n := &Node{epoch: 8, pathSeq: 2, lineCmd: current, info: Info{Selected: "pc", Route: "Relay"}}
 cancelled, stop := context.WithCancel(context.Background())
 stop()
 cases := []struct {
  name string
  ctx context.Context
  seq, epoch uint64
  selected string
 }{
  {"old sequence", context.Background(), 1, 8, "pc"},
  {"old epoch", context.Background(), 2, 7, "pc"},
  {"old peer", context.Background(), 2, 8, "old"},
  {"closed path", cancelled, 2, 8, "pc"},
 }
 for _, tc := range cases {
  t.Run(tc.name, func(t *testing.T) {
   for _, cmd := range []int{-3, -4} {
    if n.pathLine(tc.ctx, tc.seq, tc.epoch, tc.selected, cmd) {
     t.Fatal("old path dispatched a route command", cmd)
    }
   }
   if len(current)!=0 || n.info.LineBusy || n.lineResetPending {
    t.Fatal("replacement route state changed")
   }
  })
 }
 if !n.pathLine(context.Background(), 2, 8, "pc", -3) ||
  len(current)!=1 || <-current != -3 || n.info.LineNotice!="scan" {
  t.Fatal("current path cannot start an automatic comparison")
 }
 if !n.pathLine(context.Background(), 2, 8, "pc", -4) ||
  len(current)!=1 || <-current != -4 || !n.lineResetPending {
  t.Fatal("current path cannot clear a stale route preference")
 }
}

func TestScatteredAtlas(t *testing.T){
 const w,h=959,539
 now:=make([]byte,w*h*4)
 for i:=range now{now[i]=byte((i*37+i/127)%251)}
 prior:=bytes.Clone(now)
 var a tileAtlas
 var out bytes.Buffer
 for _,count:=range []int{2,17,40,3}{
  copy(prior,now)
  for i:=0;i<count-1;i++{prior[((i/30*32)*w+i%30*32)*4]^=1}
  prior[len(prior)-2]^=1
  if !a.encode(&out,now,prior,w,h,46,damage(now,prior,w,h),w*h){t.Fatal("missing atlas")}
  data:=out.Bytes()
  if string(data[:2])!="PA"||int(binary.BigEndian.Uint16(data[2:]))!=count{t.Fatal("header")}
  for i:=0;i<count;i++{
   want:=i;if i==count-1{want=509}
   if int(binary.BigEndian.Uint16(data[4+i*2:]))!=want{t.Fatal("index",i)}
  }
  img,err:=jpeg.Decode(bytes.NewReader(data[4+count*2:]))
  if err!=nil||img.Bounds().Dx()!=min(16,count)*32||img.Bounds().Dy()!=(count+15)/16*32{t.Fatal("bad jpeg",err)}
  if count==2{
   var full bytes.Buffer
   if err:=jpeg.Encode(&full,&image.RGBA{Pix:now,Stride:w*4,Rect:image.Rect(0,0,w,h)},&jpeg.Options{Quality:46});err!=nil{t.Fatal(err)}
   t.Logf("two distant tiles, synthetic textured desktop: %d -> %d bytes",full.Len(),len(data)-2)
  }
 }
 clear(prior)
 if a.encode(&out,now,prior,w,h,46,image.Rect(0,0,w,h),w*h){t.Fatal("dense fallback")}
}
