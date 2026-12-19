package mesh
import (
 "bytes"
 "encoding/json"
 "io"
 "net/http"
 "os"
 "testing"
 "time"
 "compress/zlib"
 "encoding/binary"
)

func TestRelayAsia160(t *testing.T){
 if os.Getenv("RUNNER_OS")!="Windows"||os.Getenv("GITHUB_REF_NAME")!="test/relay-161"{t.Skip()}
 c:=&http.Client{Timeout:8*time.Second}
 get:=func(path string,v any)bool{
  r,e:=c.Get("https://api.globalping.io/v1/"+path)
  if e!=nil{t.Log(e);return false}
  defer r.Body.Close()
  if r.StatusCode!=200{t.Log("Asia service",r.StatusCode);return false}
  return json.NewDecoder(io.LimitReader(r.Body,12<<20)).Decode(v)==nil
 }
 type location struct{Country,City,Network string; ASN int}
 var probes []struct{Location location}
 if !get("probes",&probes){t.Log("Asia inventory unavailable");return}
 seen:=map[string]map[int]bool{}
 for _,p:=range probes{
  l:=p.Location
  if l.Country!="CN"&&l.Country!="TW"&&l.Country!="HK"{continue}
  if seen[l.Country]==nil{seen[l.Country]=map[int]bool{}}
  if !seen[l.Country][l.ASN]{t.Log("Asia inventory",l.Country,l.ASN,l.Network);seen[l.Country][l.ASN]=true}
 }
 t.Log("Asia networks",len(seen["CN"]),len(seen["HK"]),len(seen["TW"]))
 var locations []map[string]any
 for _,asn:=range []int{9808,56041,56047,56048,24445,4134,4812,23650,4837,17621}{
  if seen["CN"][asn]{locations=append(locations,map[string]any{"country":"CN","asn":asn,"limit":1})}
 }
 if len(locations)==0{return}
 // Use only the public HTTPS latency endpoint. No user or peer data.
 for _,host:=range []string{"derp20b.tailscale.com","derp20c.tailscale.com","derp20d.tailscale.com","derp7e.tailscale.com","derp3e.tailscale.com"}{
  b,_:=json.Marshal(map[string]any{"type":"http","target":host,"locations":locations,"measurementOptions":map[string]any{"protocol":"HTTPS","request":map[string]any{"method":"GET","path":"/derp/latency-check"}}})
  r,e:=c.Post("https://api.globalping.io/v1/measurements","application/json",bytes.NewReader(b))
  if e!=nil{t.Log("Asia request",e);return}
  var ref struct{ID string}
  body,_:=io.ReadAll(io.LimitReader(r.Body,1024));r.Body.Close()
  if json.Unmarshal(body,&ref)!=nil||ref.ID==""{t.Log("Asia service",r.StatusCode,string(body));return}
  for i:=0;i<14;i++{
   time.Sleep(time.Second)
   var report struct{Status string;Results []struct{Probe location;Result struct{Status string;StatusCode int;Timings map[string]float64}}}
   if !get("measurements/"+ref.ID,&report){return}
   if i<13&&report.Status!="finished"{continue}
   for _,v:=range report.Results{t.Log("Asia HTTPS",host,v.Probe.Country,v.Probe.City,v.Probe.ASN,v.Result.Status,v.Result.StatusCode,v.Result.Timings)}
   break
  }
 }
}

func TestRelayPlanes160(t *testing.T){
 img:=editorFixture()
 var ink inkWriter
 var sizes [4]int
 for _,y:=range []int{0,96,288,432,576,720,864,1008}{
  h:=min(144,1080-y)
  if y==0{h=96}
  if y==96{h=192}
  frame:=ink.encode(img.Pix[y*img.Stride:(y+h)*img.Stride],1920,h,y)
  start:=3+2*((1920*h+7)/8)
  raw:=ink.raw[:binary.BigEndian.Uint32(frame[6:])]
  n:=(len(raw)-start)/3
  for mode:=0;mode<4;mode++{
   shuffled:=bytes.Clone(raw)
   for j:=0;j<3;j++{

    for i:=0;i<n;i++{
     v:=raw[start+i*3+j]
     if mode>=2&&j!=1{v-=raw[start+i*3+1]}
     if mode%2==1{shuffled[start+j*n+i]=v}else{shuffled[start+3*i+j]=v}
    }
   }
   var b bytes.Buffer
   z,_:=zlib.NewWriterLevel(&b,6);z.Write(shuffled);z.Close()
   sizes[mode]+=b.Len()+14; if y==0{t.Log("planes161 first",mode,b.Len(),n)}
  }
 }
 t.Log("planes161 baseline planar green both",sizes)
}
