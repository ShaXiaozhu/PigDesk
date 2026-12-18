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
}
