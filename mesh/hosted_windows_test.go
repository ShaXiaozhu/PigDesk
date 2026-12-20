package mesh
import("testing";"time";"os";"runtime")
func TestHostedDesktop(t *testing.T){
 if os.Getenv("PIGDESK_LAB")!="1"||os.Getenv("RUNNER_ENVIRONMENT")!="github-hosted"{t.Skip("hosted only")}
 runtime.LockOSThread();defer runtime.UnlockOSThread()
 d,_:=screens()
 if len(d)==0{t.Fatal("no interactive display")}
 var cap captureState
 defer cap.releaseSurface()
 p,_:=(options{fast:true,patch:true,adaptive:true}).resolve(d,profiles[2])
 p.screenPNG=true;p.bands=&bandFrame{}
 start:=time.Now()
 if cap.capture(p)==nil||len(p.bands.pixels)==0{t.Fatal("no accessible GDI desktop")}
 elapsed:=time.Since(start)
 for _,enabled:=range []bool{false,true}{
 p.screenPNG=enabled
 p.bands.encode=0
 var writer relayWriter
 sink:=&wireSink{}
 n,err:=writer.bands(sink,&videoWriter{},p)
 if err!=nil{t.Fatal(err)}
 t.Logf("GDI lossless=%t %dx%d capture=%v encode=%v bytes=%d",enabled,p.width,p.height,elapsed,p.bands.encode,n)
}

 // Force a full refresh during a speculative patch. Neither the old
 // reference nor the JPEG scratch buffer should have been rewritten.
 p.bands=nil
 p.scroll=true
 deferred:=false
 p.deferred=&deferred
 cap.patches=120
 cap.last=video{}
 previous:=&cap.previous[0]
 cap.jpeg.Reset()
 cap.jpeg.WriteString("untouched")
 start=time.Now()
 if data:=cap.capture(p);data==nil||len(data)!=0||!deferred||previous!=&cap.previous[0]||cap.patches!=120||cap.jpeg.String()!="untouched"{
  t.Fatal("full preview encoded or committed")
 }
 t.Logf("deferred GDI refresh without JPEG=%v",time.Since(start))
 p.deferred=nil
 p.bands=&bandFrame{}
 if cap.capture(p)==nil||len(p.bands.pixels)==0{t.Fatal("lost next refresh")}
 original:=&cap.previous[0]
 cap.patches=17;cap.dirty=3
 p.bands=&bandFrame{force:true,stale:func()bool{return true}}
 if cap.capture(p)==nil||p.bands.rollback==nil{t.Fatal("missing rollback")}
 if _,err:=(&relayWriter{}).bands(&wireSink{},&videoWriter{},p);err!=nil||!p.bands.aborted||&cap.previous[0]!=original||cap.patches!=17||cap.dirty!=3{t.Fatal("GDI rollback",err)}
 t.Log("GDI cancellation restored last committed reference")
 p.bands=&bandFrame{force:true}
 if cap.capture(p)==nil||len(p.bands.pixels)!=p.width*p.height*4||p.bands.prior!=nil{t.Fatal("explicit refresh requires all pixels")}
}

// Capture only a hosted, disposable desktop. Never mark a VM result as
// proof of physical-GPU performance, and never save captured screen pixels.
func TestHostedDup163(t *testing.T){
 if os.Getenv("PIGDESK_LAB")!="1"||os.Getenv("RUNNER_ENVIRONMENT")!="github-hosted"{t.Skip("hosted only")}
 runtime.LockOSThread();defer runtime.UnlockOSThread()
 list,_:=screens();if len(list)==0{t.Skip("no interactive display")}
 d:=list[0]
 p:=video{display:d,width:d.w,height:d.h,hide:true,fast:true}
 if !desktopDupEligible(p){t.Skip("not an eligible native capture size")}
 raw:=make([]byte,p.width*p.height*4)
 var baseline,attempt captureState
 defer baseline.releaseSurface();defer attempt.releaseSurface()
 gdi:=p;gdi.fast=false
 var samplesGDI,samplesDXGI,samplesFallback []time.Duration
 for i:=0;i<8;i++{
  start:=time.Now();if !baseline.readPixels(gdi,raw){t.Fatal("GDI unavailable")}
  samplesGDI=append(samplesGDI,time.Since(start))
 }
 // Allow asynchronous setup, but ensure it never prevents ordinary capture.
 // Unsupported virtual GPU, hidden/baked cursor, no fresh compositor frame,
 // and uncertain pixel parity all correctly take the GDI fallback.
 for i:=0;i<24;i++{
  start:=time.Now();if !attempt.readPixels(p,raw){t.Fatal("fast path lost the GDI fallback")}
  took:=time.Since(start)
  if attempt.lastFast{
   if !attempt.dupChecked{t.Fatal("DXGI accepted without exact GDI pixel parity")}
   samplesDXGI=append(samplesDXGI,took)
  }else{samplesFallback=append(samplesFallback,took)}
  time.Sleep(10*time.Millisecond)
 }
 t.Logf("CAPTURE163 GH-hosted-VM native=%dx%d GDI_only=%v DXGI_verified_fresh=%v GDI_fallback=%v DXGI_available=%t exact_parity=%t",p.width,p.height,samplesGDI,samplesDXGI,samplesFallback,attempt.dup!=nil,attempt.dupChecked)
}

func TestRelayDupEligible163(t *testing.T){
 p:=video{display:display{0,0,1920,1080},width:1920,height:1080,fast:true,hide:true}
 if !desktopDupEligible(p){t.Fatal("native capture should be eligible")}
 scaled:=p;scaled.width=1280;scaled.height=720
 if desktopDupEligible(scaled){t.Fatal("scaled capture must remain GDI")}
 legacy:=p;legacy.hide=false
 if desktopDupEligible(legacy){t.Fatal("legacy cursor rendering must remain GDI")}
 legacy.cursor=&[5]byte{}
 if !desktopDupEligible(legacy){t.Fatal("negotiated arrow should support duplication")}
 p.fast=false
 if desktopDupEligible(p){t.Fatal("ordinary capture should retain GDI")}
}
