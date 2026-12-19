package mesh
import(
 "context"
 "crypto/sha256"
 "encoding/json"
 "io"
 "net/http"
 "os"
 "strings"
 "sync"
 "testing"
 "time"
 "tailscale.com/tailcfg"
)

// Opt in via PIGDESK_FLEET=1 or the dedicated hosted runner branch. Keep source addresses
// out of logs. Two independently encoded full frames, then reverse them
// on the same warm transport; never send a real desktop or device ID.
func TestRelayFleet(t *testing.T){
 if os.Getenv("PIGDESK_FLEET")!="1"&&(os.Getenv("GITHUB_REF_NAME")!="test/relay-159"||os.Getenv("RUNNER_ENVIRONMENT")!="github-hosted"){t.Skip()}
 c:=http.Client{Timeout:7*time.Second}
 if r,e:=c.Get("https://www.cloudflare.com/cdn-cgi/trace");e==nil{
  b,_:=io.ReadAll(io.LimitReader(r.Body,4096));r.Body.Close()
  for _,field:=range strings.Fields(string(b)){
   if strings.HasPrefix(field,"ip="){sum:=sha256.Sum256([]byte(field));t.Logf("fleet exit=%x",sum[:6])}
   if strings.HasPrefix(field,"loc=")&&len(field)==6{t.Log("fleet",field)}
   if strings.HasPrefix(field,"colo=")&&len(field)==8{t.Log("fleet",field)}
  }
 }
 r,e:=c.Get("https://login.tailscale.com/derpmap/default")
 if e!=nil{t.Fatal(e)}
 defer r.Body.Close()
 var dm tailcfg.DERPMap
 if json.NewDecoder(io.LimitReader(r.Body,2<<20)).Decode(&dm)!=nil{t.Fatal("no relay map")}
 p:=editorVideo()
 p.bands.ink,p.bands.force,p.bands.lead=true,true,true
 var w relayWriter
 var frames [][]byte
 for i:=0;i<2;i++{
  sink:=&wireSink{}
  if _,e:=w.bands(sink,&videoWriter{},p);e!=nil{t.Fatal(e)}
  frames=append(frames,sink.payload.Bytes())
  for j:=0;j<len(p.bands.pixels);j+=4{p.bands.pixels[j]^=255}
 }
 frames=append(frames,frames[1],frames[0])
 var wg sync.WaitGroup
 sem:=make(chan struct{},4)
 n:=0
 for _,r:=range relayLines(&dm){
  for _,ep:=range r.endpoints{
   n++
   wg.Add(1);sem<-struct{}{}
   go func(code string,node relayEndpoint){
    defer wg.Done()
    defer func(){<-sem}()
    ctx,stop:=context.WithTimeout(context.Background(),9*time.Second)
    defer stop()
    d,e:=sampleRelay(ctx,node,frames)
    if e!=nil{t.Logf("fleet %s %s failed",code,node.host);return}
    t.Logf("fleet %s %s us=%d,%d,%d,%d",code,node.host,d[0].Microseconds(),d[1].Microseconds(),d[2].Microseconds(),d[3].Microseconds())
   }(r.Code,ep)
  }
 }
 wg.Wait()
 t.Logf("fleet attempted=%d bytes=%d,%d",n,len(frames[0]),len(frames[1]))
}
