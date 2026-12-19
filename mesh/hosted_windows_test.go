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
