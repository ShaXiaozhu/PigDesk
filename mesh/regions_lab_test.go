package mesh

import(
 "bytes"
 "context"
 "encoding/json"
 "encoding/binary"
 "io"
 "image"
 "net/http"
 "testing"
 "time"

 "tailscale.com/derp/derphttp"
 "tailscale.com/net/netmon"
 "tailscale.com/tailcfg"
 "tailscale.com/types/key"
 "tailscale.com/types/logger"
)

// Called once by the opt-in public relay lab. No device identity, real
// screen or production connection is used. Measure two complete 1080p
// images after a warm echo on each selected official endpoint.
func sampleRelay(ctx context.Context,ep relayEndpoint,frames [][]byte)([4]time.Duration,error){
 var times [4]time.Duration
 mon:=netmon.NewStatic()
 defer mon.Close()
 a,b:=labPeer{k:key.NewNode()},labPeer{k:key.NewNode()}
 a.remote,b.remote=b.k.Public(),a.k.Public()
 for _,p:=range []*labPeer{&a,&b}{
  c,e:=derphttp.NewClient(p.k,"https://"+ep.host+"/derp",logger.Discard,mon)
  if e!=nil{return times,e}
  p.client=c
  defer c.Close()
  if e=c.Connect(ctx);e!=nil{return times,e}
 }
 stop:=context.AfterFunc(ctx,func(){a.client.Close();b.client.Close()})
 defer stop()
 // Wait for both clients to finish registering before the warm echo.
 time.Sleep(150*time.Millisecond)
 for i:=-1;i<len(frames);i++{
  start:=time.Now()
  q:=[]byte{byte(i+1)}
  if e:=a.send(q);e!=nil{return times,e}
  request,e:=b.read()
  if e!=nil||!bytes.Equal(q,request){return times,io.ErrUnexpectedEOF}
  data:=q
  if i>=0{data=frames[i]}
  stream:=&labStream{peer:b}
  if _,e=stream.Write(data);e!=nil{return times,e}
  for pos:=0;pos<len(data);{
   part,e:=a.read()
   if e!=nil||len(part)<=4||int(binary.BigEndian.Uint32(part))!=pos||!bytes.HasPrefix(data[pos:],part[4:]){return times,io.ErrUnexpectedEOF}
   pos+=len(part)-4
  }
  if i>=0{times[i]=time.Since(start)}
 }
 return times,nil
}
func regionalLab(t *testing.T){
 ctx,cancel:=context.WithTimeout(context.Background(),50*time.Second)
 defer cancel()
 c:=http.Client{Timeout:5*time.Second}
 res,e:=c.Get("https://login.tailscale.com/derpmap/default")
 if e!=nil{t.Log("regional map unavailable");return}
 defer res.Body.Close()
 var dm tailcfg.DERPMap
 if json.NewDecoder(io.LimitReader(res.Body,2<<20)).Decode(&dm)!=nil{return}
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
 // Alternate old and new payloads on one warm connection per region.
 // Both use the same 48 px scroll, quality, framing and compression.
 var pans [][]byte
 before,after:=panSurface(0),panSurface(1)
 for _,compact:=range []bool{false,true}{
  var out bytes.Buffer
  a:=tileAtlas{compact:compact}
  if !a.scroll(&out,after,before,1920,1080,86,image.Rect(0,0,1920,1080),1920*1080){t.Fatal("pan")}
  kind,packet:=w.pack(11,out.Bytes()[2:])
  sink:=&wireSink{}
  if e:=(&videoWriter{}).send(sink,kind,packet);e!=nil{t.Fatal(e)}
  pans=append(pans,sink.payload.Bytes())
 }
 for _,r:=range relayLines(&dm){
  if r.Code!="sin"&&r.Code!="tok"&&r.Code!="lax"&&r.Code!="sea"{continue}
  measured:=false
  for _,ep:=range r.endpoints[:min(2,len(r.endpoints))]{
   if ctx.Err()!=nil{return}
   limit,stop:=context.WithTimeout(ctx,6500*time.Millisecond)
   samples:=frames
   if !measured{samples=append(samples,pans...)}
   pair,e:=sampleRelay(limit,ep,samples)
   stop()
   if e!=nil{t.Log("regional sample unavailable",ep.host,e);continue}
   if !measured{t.Logf("regional sample scroll %s bytes=%d -> %d ms=%d -> %d",r.Code,len(pans[0]),len(pans[1]),pair[2].Milliseconds(),pair[3].Milliseconds())}
   measured=true
   t.Logf("regional sample %s %s verified=%d+%d ms=%d,%d",r.Code,ep.host,len(frames[0]),len(frames[1]),pair[0].Milliseconds(),pair[1].Milliseconds())
  }
 }
}
