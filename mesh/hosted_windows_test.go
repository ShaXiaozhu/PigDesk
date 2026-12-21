package mesh
import("bytes";"sort";"testing";"time";"os";"runtime";"syscall";"unsafe")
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
 t.Run("changing",func(t *testing.T){testHostedDup163(t,1,false,false)})
 t.Run("changing-with-trigger",func(t *testing.T){testHostedDup163(t,1,false,true)})
 if os.Getenv("PIGDESK_DXGI_STAGE163")=="1"{
  t.Run("changing-staging",func(t *testing.T){testHostedDup163(t,1,true,false)})
  t.Run("settled-staging",func(t *testing.T){testHostedDup163(t,3,true,false)})
 }
 t.Run("settled",func(t *testing.T){testHostedDup163(t,3,false,false)})
 t.Run("settled-with-trigger",func(t *testing.T){testHostedDup163(t,3,false,true)})
}

func testHostedDup163(t *testing.T, flushCount int, forceStaging, presentFence bool){
 runtime.LockOSThread();defer runtime.UnlockOSThread()
 list,desktop:=screens();if len(list)==0{t.Skip("no interactive display")}
 d:=list[0]
 p:=video{display:d,width:d.w,height:d.h,hide:true,fast:true}
 if !desktopDupEligible(p){t.Skip("not an eligible native capture size")}
 raw:=make([]byte,p.width*p.height*4)
 var baseline captureState
 attempt:=captureState{diagnosticForceStaging:forceStaging}
 defer baseline.releaseSurface();defer attempt.releaseSurface()
 // Create a temporary, opaque topmost test window covering just the hosted
 // primary monitor. Produce alternating synthetic color fields; compare all
 // captured pixels with the expected RGBA (not just a checksum or timestamp).
 u:=syscall.NewLazyDLL("user32.dll");g:=syscall.NewLazyDLL("gdi32.dll")
 k:=syscall.NewLazyDLL("kernel32.dll");dwm:=syscall.NewLazyDLL("dwmapi.dll")
 color:=uintptr(0)
 name,_:=syscall.UTF16PtrFromString("PigDeskSyntheticCapture163")
 instance,_,_:=k.NewProc("GetModuleHandleW").Call(0)
 cursor,_,_:=u.NewProc("LoadCursorW").Call(0,32512)
 setCursor := u.NewProc("SetCursor")
 wndProc:=syscall.NewCallback(func(hwnd,msg,wp,lp uintptr)uintptr{
  if msg == 0x20 && cursor != 0 { // WM_SETCURSOR for the synthetic window.
   setCursor.Call(cursor)
   return 1
  }
  if msg==0x14{return 1} // WM_ERASEBKGND: the paint covers the client area.
  if msg==0xf{
   var paint [16]uintptr;var rect [4]int32
   dc,_,_:=u.NewProc("BeginPaint").Call(hwnd,uintptr(unsafe.Pointer(&paint[0])))
   brush,_,_:=g.NewProc("CreateSolidBrush").Call(color)
   u.NewProc("GetClientRect").Call(hwnd,uintptr(unsafe.Pointer(&rect[0])))
   u.NewProc("FillRect").Call(dc,uintptr(unsafe.Pointer(&rect[0])),brush)
   g.NewProc("DeleteObject").Call(brush)
   u.NewProc("EndPaint").Call(hwnd,uintptr(unsafe.Pointer(&paint[0])))
   return 0
  }
  r,_,_:=u.NewProc("DefWindowProcW").Call(hwnd,msg,wp,lp);return r
 })
 wc:=struct{style uint32;proc uintptr;clsExtra,wndExtra int32;instance,icon,cursor,background,menu,name uintptr}{proc:wndProc,instance:instance,cursor:cursor,name:uintptr(unsafe.Pointer(name))}
 atom,_,e:=u.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&wc)))
 if atom==0{t.Skipf("cannot register hosted test window: %v",e)}
 defer u.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(name)),instance)
 hwnd,_,e:=u.NewProc("CreateWindowExW").Call(0x08000088,uintptr(unsafe.Pointer(name)),0,0x80000000,uintptr(d.x),uintptr(d.y),uintptr(d.w),uintptr(d.h),0,0,instance,0)
 if hwnd==0{t.Skipf("cannot create hosted test window: %v",e)}
 defer u.NewProc("DestroyWindow").Call(hwnd)
 getCursorPos := u.NewProc("GetCursorPos")
 setCursorPos := u.NewProc("SetCursorPos")
 getCursorInfo := u.NewProc("GetCursorInfo")
 peekMessage := u.NewProc("PeekMessageW")
 dispatchMessage := u.NewProc("DispatchMessageW")
 showCursor := u.NewProc("ShowCursor")
 // Windows can start with a negative display count when a VM has no
 // mouse installed. Balance all calls on this locked fixture thread.
 visibleCalls, displayCount := 0, int32(-1)
 for visibleCalls < 8 && displayCount < 0 {
  count, _, _ := showCursor.Call(1)
  displayCount = int32(count)
  visibleCalls++
 }
 defer func() {
  for i := 0; i < visibleCalls; i++ {
   showCursor.Call(0)
  }
 }()
 var prior [2]int32
 savedCursor, _, _ := getCursorPos.Call(uintptr(unsafe.Pointer(&prior)))
 if savedCursor != 0 {
  defer setCursorPos.Call(uintptr(prior[0]), uintptr(prior[1]))
 }
 // MSG from winuser.h. Drain only this fixture window's messages and
 // bound dispatch work so neither capture timer measures GUI processing.
 var message struct {
  window uintptr
  id uint32
  wParam, lParam uintptr
  time uint32
  point [2]int32
  private uint32
 }
 var cursorInfo struct {
  size, flags uint32
  handle uintptr
  position [2]int32
 }
 var cursorMoves, cursorMatches, cursorVisibleArrow, fixtureMessages int
 var cursorInfoRead, cursorShowing, cursorSuppressed, cursorArrowHandle int
 var mouseMoves int
 if ok,_,_:=u.NewProc("SetWindowPos").Call(hwnd,^uintptr(0),0,0,0,0,0x0053);ok==0{t.Skip("cannot show hosted test window")}
 flush:=dwm.NewProc("DwmFlush")
 if err:=flush.Find();err!=nil{t.Skip("cannot synchronize hosted compositor")}
 readQPC:=func(proc *syscall.LazyProc) int64{
  var ticks int64
  if ok,_,_:=proc.Call(uintptr(unsafe.Pointer(&ticks)));ok==0||ticks<=0{return 0}
  return ticks
 }
 qpc:=k.NewProc("QueryPerformanceCounter")
 frequency:=readQPC(k.NewProc("QueryPerformanceFrequency"))
 redraw:=u.NewProc("RedrawWindow")
 sequence := 0
 paintAndSync:=func()([3]byte,int64){
  // Unique colors make a frame from any earlier sample fail exactness.
  sequence++
  c := [3]byte{byte(sequence * 71), byte(sequence * 89), byte(sequence * 109)}
  color = uintptr(c[0]) | uintptr(c[1])<<8 | uintptr(c[2])<<16
  target := [2]int32{int32(d.x + d.w/2 + sequence%2*8), int32(d.y + d.h/2)}
  if savedCursor != 0 {
   // SetCursorPos can leave Windows in touch/pen cursor suppression.
   // Send a move-only event to this synthetic window in the hosted VM.
   x, y := int(target[0])-desktop.x, int(target[1])-desktop.y
   if x>=0&&x<desktop.w&&y>=0&&y<desktop.h&&desktop.w>1&&desktop.h>1 {
    control(1,uint16(x*65535/(desktop.w-1)),uint16(y*65535/(desktop.h-1)))
    mouseMoves++
   }
   if ok, _, _ := setCursorPos.Call(uintptr(target[0]), uintptr(target[1])); ok != 0 {
    cursorMoves++
   }
  }
  redrawQPC:=readQPC(qpc)
  redraw.Call(hwnd,0,0,0x0101)
  for i := 0; i < 32; i++ {
   if present, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&message)), hwnd, 0, 0, 1); present == 0 {
    break
   }
   dispatchMessage.Call(uintptr(unsafe.Pointer(&message)))
   fixtureMessages++
  }
  g.NewProc("GdiFlush").Call()
  for i:=0;i<flushCount;i++{flush.Call()}
  var pos [2]int32
  if ok, _, _ := getCursorPos.Call(uintptr(unsafe.Pointer(&pos))); ok != 0 && pos == target {
   cursorMatches++
  }
  cursorInfo.size = uint32(unsafe.Sizeof(cursorInfo))
  if ok, _, _ := getCursorInfo.Call(uintptr(unsafe.Pointer(&cursorInfo))); ok != 0 {
   cursorInfoRead++
   if cursorInfo.flags&1 != 0 {
    cursorShowing++
   }
   if cursorInfo.flags&2 != 0 {
    cursorSuppressed++
   }
   if cursor != 0 && cursorInfo.handle == cursor {
    cursorArrowHandle++
    if cursorInfo.flags&1 != 0 && cursorInfo.position == target {
     cursorVisibleArrow++
    }
   }
  }
  return c,redrawQPC
 }
 // Publish aggregate fixture diagnostics, including when the desktop cannot
 // produce a valid baseline. Never log positions, handles, or desktop data.
 defer func() {
  t.Logf("CAPTURE163 hosted cursor fixture frames=%d prior_cursor_readable=%t moves_accepted=%d positions_confirmed=%d visible_arrow_confirmed=%d window_messages_dispatched=%d",
   sequence, savedCursor != 0, cursorMoves, cursorMatches, cursorVisibleArrow, fixtureMessages)
  t.Logf("CAPTURE163 hosted cursor visibility show_calls=%d display_count=%d info_read=%d showing=%d suppressed=%d arrow_handle=%d injected_moves=%d",
   visibleCalls, displayCount, cursorInfoRead, cursorShowing, cursorSuppressed, cursorArrowHandle, mouseMoves)
 }()
 exact:=func(pixels []byte,c [3]byte)bool{
  for i:=0;i<len(pixels);i+=4{if pixels[i]!=c[0]||pixels[i+1]!=c[1]||pixels[i+2]!=c[2]||pixels[i+3]!=255{return false}}
  return true
 }
 gdi:=p;gdi.fast=false
 want,_:=paintAndSync()
 if !baseline.readPixels(gdi,raw)||!exact(raw,want){t.Skip("synthetic pattern not fully visible in hosted desktop; no capture comparison")}
 earlier:=map[[3]byte]bool{want:true}
 var mismatching, previousUniform, currentCorner int
 var wrongAccepted,wrongGDI,unexpectedTransfer int
 const current,earlierUniform,otherUniform,mixed=0,1,2,3
 routes:=[3]string{"unknown","system-map","staging"}
 classes:=[4]string{"current","earlier-uniform","other-uniform","mixed-or-nonopaque"}
 var ages [3][4]struct{
  accepted,beforeRedraw int
  relativeNs []int64
 }
 defer func(){
  t.Logf("CAPTURE163_AGE flushes=%d force_staging=%t present_fence=%t qpc_frequency_hz=%d wrong_accepted=%d wrong_gdi=%d unexpected_transfer=%d rejected_before_trigger=%d",flushCount,forceStaging,presentFence,frequency,wrongAccepted,wrongGDI,unexpectedTransfer,attempt.diagnosticStaleRejected)
  for route,classesByRoute:=range ages{
   for shape,stats:=range classesByRoute{
    if stats.accepted==0{continue}
    n:=len(stats.relativeNs)
    if n==0{
     t.Logf("CAPTURE163_AGE route=%s class=%s accepted=%d QPC_samples=0",routes[route],classes[shape],stats.accepted)
     continue
    }
    sort.Slice(stats.relativeNs,func(i,j int)bool{return stats.relativeNs[i]<stats.relativeNs[j]})
    t.Logf("CAPTURE163_AGE route=%s class=%s accepted=%d QPC_samples=%d before_redraw=%d at_or_after_redraw=%d present_minus_redraw_ns_min_p50_p95_max=%d/%d/%d/%d",
     routes[route],classes[shape],stats.accepted,n,stats.beforeRedraw,n-stats.beforeRedraw,stats.relativeNs[0],stats.relativeNs[(n-1)/2],stats.relativeNs[(95*n+99)/100-1],stats.relativeNs[n-1])
   }
  }
 }()
 var samplesGDI,samplesDXGI,samplesFallback []time.Duration
 // Alternate order and change the pattern before every acquisition. Same
 // pacing and presentation barrier for GDI and candidate. DwmFlush and GUI
 // drawing are outside the timer; these are only post-presentation capture times.
 for i:=0;i<20;i++{
  for j:=0;j<2;j++{
   useFast:=(i+j)%2==1
   want,redrawQPC:=paintAndSync();start:=time.Now()
   cap,config:=&baseline,gdi;if useFast{cap,config=&attempt,p}
   if presentFence{cap.diagnosticPresentAfter=redrawQPC}
   before:=cap.dupAttempts
   if !cap.readPixels(config,raw){t.Fatal("capture lost fallback")}
   took:=time.Since(start)
   isCurrent:=exact(raw,want)
   if cap.lastFast{
    present,route:=cap.dupDiagnosticPresent()
    if route<0||route>=len(routes){route=0}
    if route==0||forceStaging&&route!=2{unexpectedTransfer++}
    shape:=current
    if !isCurrent{
     wrongAccepted++
     corner:=[3]byte{raw[0],raw[1],raw[2]}
     shape=mixed
     if exact(raw,corner){
      shape=otherUniform
      if earlier[corner]{shape=earlierUniform}
     }
    }
    stat:=&ages[route][shape];stat.accepted++
    if present>0&&redrawQPC>0&&frequency>0{
     diff:=present-redrawQPC
     if diff<0{stat.beforeRedraw++}
     stat.relativeNs=append(stat.relativeNs,int64(float64(diff)*float64(time.Second)/float64(frequency)))
    }
   }else if !isCurrent{wrongGDI++}
   // Observe only already-rejected synthetic samples still owned by
   // this probe. Never save desktop pixels or alter the parity decision.
   if cap.dupAttempts>before&&len(cap.dupPixels)==len(raw){
    probe:=cap.dupPixels
    corner:=[3]byte{probe[0],probe[1],probe[2]}
    mismatching++
    if corner==want{currentCorner++}
    if earlier[corner]&&exact(probe,corner){previousUniform++}
   }
   earlier[want]=true
   if !useFast{samplesGDI=append(samplesGDI,took)
   }else if cap.lastFast{
    if !cap.dupChecked{t.Fatal("DXGI accepted without exact GDI pixel parity")}
    if isCurrent{samplesDXGI=append(samplesDXGI,took)}
   }else{samplesFallback=append(samplesFallback,took)}
  }
 }
 t.Logf("CAPTURE163 hosted parity flushes=%d mismatching_observed=%d earlier_uniform=%d current_corner=%d",flushCount,mismatching,previousUniform,currentCorner)
 t.Logf("CAPTURE163 GH-hosted-VM SYNTHETIC changing native=%dx%d GDI_only=%v DXGI_verified_fresh=%v GDI_fallback=%v DXGI_available=%t exact_parity=%t diagnostics_attempt_timeout_noPresent_pointerRejected_readback_busy_unknown_baked_unavailable_outside_shape_protected_systemMap_systemMapFailure=%v",p.width,p.height,samplesGDI,samplesDXGI,samplesFallback,attempt.dup!=nil,attempt.dupChecked,attempt.dupDiagnostics())
 t.Logf("CAPTURE163 unverified duplicate probe misses=%d (cap=4), checked=%t GDI_wrong_frames=%d",attempt.dupProbeMisses,attempt.dupChecked,wrongGDI)
 if wrongAccepted!=0||wrongGDI!=0||unexpectedTransfer!=0{
  t.Errorf("capture fixture failed: wrong GPU accepted=%d wrong GDI=%d unexpected GPU transfer=%d",wrongAccepted,wrongGDI,unexpectedTransfer)
 }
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

func TestRelayDupStride163(t *testing.T){
 // Exercise one full SIMD group plus a scalar remainder on two padded rows.
 w,h,pitch:=5,2,28
 input:=make([]byte,pitch*h)
 actual:=make([]byte,w*h*4)
 for y:=0;y<h;y++{for x:=0;x<w;x++{
  i:=y*pitch+4*x
  input[i]=byte(10+x);input[i+1]=byte(60+y);input[i+2]=byte(120+x+y);input[i+3]=byte(x+y)
 }}
 if !dupRGBA(actual,input,w,h,pitch){t.Fatal("padded row conversion failed")}
 for y:=0;y<h;y++{for x:=0;x<w;x++{
  i:=(y*w+x)*4
  if actual[i]!=byte(120+x+y)||actual[i+1]!=byte(60+y)||actual[i+2]!=byte(10+x)||actual[i+3]!=255{t.Fatalf("wrong RGBA at %d,%d: %v",x,y,actual[i:i+4])}
 }}
 if dupRGBA(actual,input[:pitch],w,h,pitch)||dupRGBA(actual,input,w,h,w*4-1){t.Fatal("invalid staging pitch accepted")}
}

func TestRelayDupSIMD163(t *testing.T){
 // Exercise tight/padded and deliberately unaligned rows, with all
 // alpha values, SIMD groups and scalar tails. Compare each pixel both
 // to the previous converter and to independently calculated RGBA.
 for _,w:=range []int{1,5,8,9,17,1920}{
  for _,pad:=range []int{0,13}{
   h:=3;pitch:=w*4+pad
   src:=make([]byte,pitch*h+2);dst:=make([]byte,w*h*4+2);expected:=make([]byte,w*h*4)
   for i:=range src{src[i]=byte(i*31+i/7)}
   dst[0]=0xab;dst[len(dst)-1]=0xcd
   for y:=0;y<h;y++{for x:=0;x<w;x++{
    s,d:=1+y*pitch+x*4,(y*w+x)*4
    copy(expected[d:d+4],[]byte{src[s+2],src[s+1],src[s],255})
   }}
   baseline:=make([]byte,len(expected))
   if !dupRGBAPath(baseline,src[1:len(src)-1],w,h,pitch,true)||!dupRGBA(dst[1:len(dst)-1],src[1:len(src)-1],w,h,pitch){t.Fatal("conversion failed")}
   if !bytes.Equal(expected,baseline)||!bytes.Equal(dst[1:len(dst)-1],baseline)||dst[0]!=0xab||dst[len(dst)-1]!=0xcd{t.Fatalf("RGBA mismatch width=%d padding=%d",w,pad)}
  }
 }
 if os.Getenv("PIGDESK_LAB")!="1"{return}
 // Same runner, same 1080p padded synthetic source, identical bytes.
 // Only measure conversion, not decode, capture or physical display.
 w,h,pitch:=1920,1080,1920*4+64
 src:=make([]byte,pitch*h);dst,baseline:=make([]byte,w*h*4),make([]byte,w*h*4)
 for i:=range src{src[i]=byte(i*31+i/7)}
 var old,new []time.Duration
 for i:=0;i<40;i++{
  for j:=0;j<2;j++{
   ref:=(i+j)%2==0;out:=dst;if ref{out=baseline}
   start:=time.Now();ok:=dupRGBAPath(out,src,w,h,pitch,ref);elapsed:=time.Since(start)
   if !ok{t.Fatal("conversion timing failed")}
   if i>=4{if ref{old=append(old,elapsed)}else{new=append(new,elapsed)}}
  }
 }
 if !bytes.Equal(dst,baseline){t.Fatal("1080p conversion changed pixels")}
 sort.Slice(old,func(i,j int)bool{return old[i]<old[j]});sort.Slice(new,func(i,j int)bool{return new[i]<new[j]})
 t.Logf("CAPTURE163 synthetic 1080p BGRA->RGBA exact=true method=%d samples=%d baseline median=%v p95=%v selected median=%v p95=%v (0=base 1=SSSE3 2=AVX2)",dupRGBAMethod(),len(old),old[len(old)/2],old[(len(old)*95+99)/100-1],new[len(new)/2],new[(len(new)*95+99)/100-1])
}

// An unhealthy, never-verified output must not make the authoritative GDI
// path pay for duplicate native acquisition at a fixed 100ms rate forever.
// Exercise the production scheduling state with a deterministic clock;
// this is an attempt-rate test, not synthetic physical GPU performance.
func TestRelayDupProbeCooldown163(t *testing.T){
 var f captureState
 now:=time.Unix(1000,0)
 for i:=0;i<5;i++{
  f.scheduleDupProbe(now,false) // no new desktop presentation
  if f.dupProbeMisses!=0||f.dupPause.Sub(now)!=100*time.Millisecond{t.Fatal("idle incorrectly degraded GPU trial",i,f.dupProbeMisses,f.dupPause.Sub(now))}
  now=f.dupPause
 }
 for i,want:=range []time.Duration{100,200,400,800,800,800}{
  f.scheduleDupProbe(now,true)
  if got:=f.dupPause.Sub(now);got!=want*time.Millisecond{t.Fatal("rejected probe retry",i,got,want*time.Millisecond)}
  now=f.dupPause
 }
 f.scheduleDupProbe(now,false)
 if f.dupProbeMisses!=4||f.dupPause.Sub(now)!=800*time.Millisecond{t.Fatal("idle cleared prior unhealthy history")}
 now=f.dupPause
 // Preserve the existing longer busy-GPU pause instead of replacing it.
 f.dupProbeMisses=0;f.dupPause=now.Add(250*time.Millisecond)
 f.scheduleDupProbe(now,true)
 if f.dupPause.Sub(now)!=250*time.Millisecond{t.Fatal("shortened busy pause")}
 f.dupChecked=true;prior,misses:=f.dupPause,f.dupProbeMisses
 f.scheduleDupProbe(now.Add(time.Second),true)
 if f.dupPause!=prior||f.dupProbeMisses!=misses{t.Fatal("changed verified GPU scheduling")}
 f.closeDup() // nil native object; reset observed display history
 if f.dupProbeMisses!=0||!f.dupPause.IsZero()||f.dupChecked{t.Fatal("close retained old output state")}

 // Model the same active desktop over two seconds, where the old policy
 // retried after 100ms and each native attempt remains rejected. GDI gets
 // every scheduled capture under both policies; only duplicate probes fall.
 start:=time.Unix(2000,0)
 var oldNext time.Time
 newer,older,gdi:=0,0,0
 for i:=0;i<200;i++{
  at:=start.Add(time.Duration(i)*10*time.Millisecond)
  gdi++
  if !at.Before(oldNext){older++;oldNext=at.Add(100*time.Millisecond)}
  if !at.Before(f.dupPause){newer++;f.scheduleDupProbe(at,true)}
 }
 if gdi!=200||older!=20||newer!=5{t.Fatal("unexpected attempt cadence",gdi,older,newer)}
 t.Logf("unverified DXGI rejected-probe scheduling only: GDI frames=%d duplicate attempts old=%d new=%d",gdi,older,newer)
}
