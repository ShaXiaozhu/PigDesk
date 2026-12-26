package mesh

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"tailscale.com/tailcfg"
	"os"
	"os/exec"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"tailscale.com/derp/derphttp"
	"tailscale.com/net/netmon"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
)

// The new diagnostic has identical, forced, independent exact RGB frames
// for every commit. Hosted direct and DERP are *not* a carrier comparison;
// direct is TCP loopback, DERP uses independently connected child processes.
// Neither measures Windows capture, real input, Flutter paint or photons.
const split163Warmup = 3
const split163TargetUS int64 = 50000
const split163KeyPrefix = "SPLIT163_KEY "
const split163AddrPrefix = "SPLIT163_ADDRESS "

type split163Peer interface {
	send([]byte) error
	read() ([]byte, error)
}

type split163TCP struct{ conn *net.TCPConn }

func (p split163TCP) send(data []byte) error {
	if len(data) > 12004 {
		return fmt.Errorf("diagnostic packet too large")
	}
	var h [4]byte
	binary.BigEndian.PutUint32(h[:], uint32(len(data)))
	for _, buf := range [][]byte{h[:], data} {
		if n, err := p.conn.Write(buf); err != nil {
			return err
		} else if n != len(buf) {
			return io.ErrShortWrite
		}
	}
	return nil
}

func (p split163TCP) read() ([]byte, error) {
	var h [4]byte
	if _, err := io.ReadFull(p.conn, h[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(h[:])
	if n == 0 || n > 12004 {
		return nil, fmt.Errorf("invalid diagnostic packet length")
	}
	b := make([]byte, n)
	_, err := io.ReadFull(p.conn, b)
	return b, err
}

type split163Sink struct {
	net.Conn
	peer split163Peer
	offset int
}

func (s *split163Sink) SetWriteDeadline(time.Time) error { return nil }
func (s *split163Sink) Write(data []byte) (int, error) {
	for sent := 0; sent < len(data); {
		end := min(len(data), sent+12000)
		n := end-sent
		if s.offset+n > splitLimit {
			return sent, fmt.Errorf("diagnostic frame too large")
		}
		packet := make([]byte, 4+n)
		binary.BigEndian.PutUint32(packet, uint32(s.offset))
		copy(packet[4:], data[sent:end])
		if err := s.peer.send(packet); err != nil {
			return sent, err
		}
		s.offset += n
		sent = end
	}
	return len(data), nil
}

// Two 1080p scenes: editor and window-switch. In each, every RGB pixel
// differs from the previous frame. The second scene is a vertically flipped
// editor with a synthetic window (toolbar, rows and alternating colors).
// No private desktop capture or stale-band/replay shortcuts.
var split163Scenes = [2]string{"editor-scroll-58px", "editor-to-window"}

func split163Fixture() [2][2]video {
	var all [2][2]video
	all[0] = splitFixture()
	all[1] = splitFixture()
	for y := 0; y < 1080; y++ {
		src := all[0][0].bands.pixels[(1079-y)*1920*4:(1080-y)*1920*4]
		dst := all[1][0].bands.pixels[y*1920*4:(y+1)*1920*4]
		copy(dst, src)
		if y >= 128 && y < 918 {
			for x := 330; x < 1590; x++ {
				color := [4]byte{238,241,245,255}
				if y < 164 || x < 520 || (y-164)%46 < 3 {
					color = [4]byte{54,76,100,255}
				} else if (y-164)%46 > 12 && (y-164)%46 < 23 && x > 570 && x < 1450 && x%17 < 11 {
					color = [4]byte{31,44,52,255}
				}
				copy(dst[x*4:x*4+4], color[:])
			}
		}
	}
	for i, v := range all[1][0].bands.pixels {
		if i%4 != 3 {
			all[1][1].bands.pixels[i] = v^255
		}
	}
    // Change only the content area, scrolling the editor up two lines.
    // Use independently decodable full frames; no dirty-region shortcuts.
    original:=all[0][0].bands.pixels
    copy(all[0][1].bands.pixels,original)
    for y:=72;y<1040;y++{
      src:=72+(y-72+58)%(1040-72)
      copy(all[0][1].bands.pixels[4*(1920*y+300):4*(1920*y+1450)],original[4*(1920*src+300):4*(1920*src+1450)])
    }
    copy(all[1][1].bands.pixels,original)
	return all
}

func split163Host(t *testing.T, peer split163Peer, count int, scenes [2][2]video) {
	for {
		req, err := peer.read()
		if err != nil { t.Fatal(err) }
		if !bytes.Equal(req, []byte("hello162")) { t.Fatal("unexpected diagnostic hello") }
		if err := peer.send([]byte("ready162")); err != nil { t.Fatal(err) }
		break
	}
	for scene, frames := range scenes {
		var paired [2]relayWriter
        for _,r:=range []**relayWriter{&paired[0].spare,&paired[0].tail[0],&paired[0].tail[1]}{
          *r=&relayWriter{ink:inkWriter{singleRows:true}}
        }
        paired[0].ink.singleRows=true
        for i := 0; i < split163Warmup+count; {
			req, err := peer.read()
			if err != nil { t.Fatal(err) }
			if bytes.Equal(req, []byte("hello162")) {
				if err = peer.send([]byte("ready162")); err != nil { t.Fatal(err) }
				continue
			}
			if !bytes.Equal(req, []byte{'R',byte(scene),byte(i)}) { t.Fatal("unexpected synthetic request") }
			p := frames[i%2]
			p.bands.encode = 0
			sink := &split163Sink{peer:peer}
			start := time.Now()
			w:=&paired[(i/2)%2]
            n, err := w.bands(sink, &videoWriter{}, p)
			elapsed := time.Since(start).Microseconds()
			if err != nil || n != sink.offset || n <= 0 || n > splitLimit { t.Fatal("invalid production frame", n, err) }
			var end [4]byte
			binary.BigEndian.PutUint32(end[:], uint32(n))
			if err = peer.send(end[:]); err != nil { t.Fatal(err) }
			fmt.Printf("SPLIT163_HOST scene=%s sample=%d warmup=%t bytes=%d encodeUs=%d encodeAndSendUs=%d\n",split163Scenes[scene],i,i<split163Warmup,n,p.bands.encode.Microseconds(),elapsed)
			i++
		}
	}
	if os.Getenv("REGION172")=="hkg"{
		request,e:=peer.read()
		if e!=nil||!bytes.Equal(request,[]byte("two-ends")){t.Fatal("missing survey request",e)}
		rows:=probeSplit172(t)
		data:=encodeSurvey(172,rows)
		if len(data)<6{t.Fatal("host missing timing data")}
		if e=peer.send(data);e!=nil{t.Fatal(e)}
		choice,e:=peer.read();if e!=nil{t.Fatal(e)}
		saveSplit172(t,choice,rows)
		if e=peer.send([]byte("ok172"));e!=nil{t.Fatal(e)}
	}
	done, err := peer.read()
	if err != nil || !bytes.Equal(done, []byte("done163")) { t.Fatal("controller did not finish",err) }
}

type split163Stats struct {
	median,p95,max int64
	under50 int
}

func split163Quantiles(samples []int64) split163Stats {
	var s split163Stats
	if len(samples)==0 { return s }
	a := append([]int64(nil), samples...)
	sort.Slice(a,func(i,j int)bool{return a[i]<a[j]})
	s.median=(a[(len(a)-1)/2]+a[len(a)/2])/2
	s.p95=a[(95*len(a)+99)/100-1]
	s.max=a[len(a)-1]
	for _,n:=range a {if n<=split163TargetUS {s.under50++}}
	return s
}

func split163Control(t *testing.T, peer split163Peer, count int, scenes [2][2]video) {
	// Bounded by the external connection deadline; repeated hello tolerates
	// the peer joining public DERP later. No retry of measured requests.
	stop := make(chan struct{})
	sent := make(chan error,1)
	go func(){
		tick:=time.NewTicker(750*time.Millisecond)
		defer tick.Stop()
		for{
			if err:=peer.send([]byte("hello162"));err!=nil{sent<-err;return}
			select{case <-stop:sent<-nil;return;case <-tick.C:}
		}
	}()
	got,err:=peer.read()
	close(stop)
	sendErr:=<-sent
	if err!=nil||sendErr!=nil||!bytes.Equal(got,[]byte("ready162")) {t.Fatal("split handshake failed",err,sendErr)}
	baseline,firstLow:=0,0
	for scene,frames:=range scenes {
		var first,strip,full,sizes []int64
		for i:=0;i<split163Warmup+count;i++{
			start:=time.Now()
			if err=peer.send([]byte{'R',byte(scene),byte(i)});err!=nil{t.Fatal(err)}
			x,err:=splitReadFrame(peer,frames[i%2],start)
			if err!=nil{t.Fatal("scene",split163Scenes[scene],"sample",i,err)}
			warmup:=i<split163Warmup
			fmt.Printf("SPLIT163_FRAME scene=%s sample=%d warmup=%t firstPacketUs=%d firstStripDecodedUs=%d endMarkerUs=%d fullDecodedUs=%d bytes=%d pixelExact=true\n",split163Scenes[scene],i,warmup,x.firstPacket,x.firstStrip,x.endMarker,x.fullDecode,x.bytes)
			if warmup {continue}
			first,strip,full,sizes=append(first,x.firstPacket),append(strip,x.firstStrip),append(full,x.fullDecode),append(sizes,int64(x.bytes))
		}
		if scene==0{
			baseline=int((max(full[0],full[1])+999)/1000)
			firstLow=int((min(strip[0],strip[1])+999)/1000)
		}
		a,b,c,d:=split163Quantiles(first),split163Quantiles(strip),split163Quantiles(full),split163Quantiles(sizes)
		fmt.Printf("SPLIT163_RESULT scene=%s samples=%d firstPacketMedianUs=%d firstPacketP95Us=%d firstStripMedianUs=%d firstStripP95Us=%d fullDecodedMedianUs=%d fullDecodedP95Us=%d fullDecodedMaxUs=%d fullDecodedWithin50=%d medianBytes=%d pixelExact=true physicalDisplayMeasured=false\n",split163Scenes[scene],count,a.median,a.p95,b.median,b.p95,c.median,c.p95,c.max,c.under50,d.median)
	}
	if os.Getenv("REGION172")=="hkg"{
		if err=peer.send([]byte("two-ends"));err!=nil{t.Fatal(err)}
		rows:=probeSplit172(t)
		data,e:=peer.read()
		if e!=nil{t.Fatal(e)}
		ch:=make(chan int,1)
		n:=Node{lineCmd:ch,info:Info{Route:"Relay",RouteSurvey:172}}
		n.ReportSurvey(data)
		hints:=n.takeSurvey(ch)
		for _,l:=range rows{fmt.Printf("LEGS172 region=%s controller=%d host=%d ms\n",l.Code,l.MS,hints[l.ID])}
		picks:=twoEndPlan(rows,hints,"hkg","hkg",false,baseline,firstLow)
        if picks[0]<0||picks[1]<0{t.Fatal("two comparable candidates unavailable",baseline,firstLow,picks)}
        choice:=[]byte(rows[picks[0]].Code+","+rows[picks[1]].Code)
        fmt.Printf("CANDIDATE172 firstLowMs=%d baselineMs=%d chosen=%s\n",firstLow,baseline,choice)
		saveSplit172(t,choice,rows)
		if e=peer.send(choice);e!=nil{t.Fatal(e)}
		ok,e:=peer.read();if e!=nil||!bytes.Equal(ok,[]byte("ok172")){t.Fatal("missing selection receipt",e)}
	}
	if err=peer.send([]byte("done163"));err!=nil{t.Fatal(err)}
}

func split163Revision() string {
	if info,ok:=debug.ReadBuildInfo();ok{
		for _,v:=range info.Settings {if v.Key=="vcs.revision"{return v.Value}}
	}
	return "unavailable"
}

func TestRelaySplit163(t *testing.T) {
	role:=os.Getenv("PIGDESK_SPLIT163_ROLE")
	if role==""{t.Skip("explicit split diagnostic")}
	if role!="host"&&role!="control"{t.Fatal("invalid role")}
	count:=40
	if s:=os.Getenv("PIGDESK_SPLIT163_COUNT");s!=""{
		var err error
		count,err=strconv.Atoi(s);if err!=nil||count<20||count>40{t.Fatal("20..40 measured frames per scene")}
	}
	mode:=os.Getenv("PIGDESK_SPLIT163_MODE")
	ctx,cancel:=context.WithTimeout(context.Background(),120*time.Second)
	defer cancel()
	scenes:=split163Fixture()
	var peer split163Peer
	path,region,node:="","",""
	switch mode {
	case "direct-loopback":
		path="hosted-loopback-only"
		var c *net.TCPConn
		if role=="host" {
			l,err:=net.ListenTCP("tcp4",&net.TCPAddr{IP:net.IPv4(127,0,0,1)});if err!=nil{t.Fatal(err)}
			defer l.Close()
			l.SetDeadline(time.Now().Add(30*time.Second))
			fmt.Println(split163AddrPrefix+l.Addr().String())
			conn,err:=l.AcceptTCP();if err!=nil{t.Fatal(err)}
			c=conn
		}else{
			addr,err:=net.ResolveTCPAddr("tcp4",os.Getenv("PIGDESK_SPLIT163_ADDR"))
			if err!=nil||!addr.IP.IsLoopback(){t.Fatal("only loopback diagnostic address is allowed")}
			d:=net.Dialer{Timeout:5*time.Second}
			conn,err:=d.DialContext(ctx,"tcp4",addr.String());if err!=nil{t.Fatal(err)}
			c=conn.(*net.TCPConn)
		}
		defer c.Close()
		c.SetNoDelay(true)
		c.SetDeadline(time.Now().Add(110*time.Second))
		peer=split163TCP{c}
	case "public-derp":
		path="public-DERP-codec-only"
		node=os.Getenv("PIGDESK_SPLIT163_RELAY")
		if os.Getenv("LAB172")=="split"{
			code:=os.Getenv("REGION172")
			if code=="chosen"||code=="backup"{
				b,e:=os.ReadFile("."+code);if e!=nil{t.Fatal(e)}
				code=string(b)
			}
			official,e:=splitOfficialHosts(ctx);if e!=nil{t.Fatal(e)}
			var nodes []string
			for h,r:=range official{if r==code{nodes=append(nodes,h)}}
			sort.Strings(nodes)
			if len(nodes)==0{t.Fatal("no official node for requested region")}
			node=nodes[0]
		}
		if !publicDERP.MatchString(node){t.Fatal("specify an official public DERP hostname")}
		k:=key.NewNode()
		if os.Getenv("LAB172")=="split"{
			data,err:=os.ReadFile(".one-run-node");if err!=nil{t.Fatal(err)}
			if json.Unmarshal(data,&k)!=nil||k.IsZero(){t.Fatal("missing one-run identity")}
		}else{
			pub,err:=k.Public().MarshalText();if err!=nil{t.Fatal(err)}
			fmt.Println(split163KeyPrefix+string(pub))
		}
		fmt.Println("Paste counterpart ephemeral public key (test identities only):")
		rd:=bufio.NewReader(io.LimitReader(os.Stdin,256))
		line,err:=rd.ReadString('\n');if err!=nil{t.Fatal(err)}
		var remote key.NodePublic
		if err=remote.UnmarshalText([]byte(strings.TrimSpace(line)));err!=nil||remote==k.Public()||remote==(key.NodePublic{}){t.Fatal("invalid counterpart key")}
		hosts,err:=splitOfficialHosts(ctx);if err!=nil{t.Fatal(err)}
		if region=hosts[node];region==""{t.Fatal("node absent from current official DERP map")}
		mon:=netmon.NewStatic();defer mon.Close()
		client,err:=derphttp.NewClient(k,"https://"+node+"/derp",logger.Discard,mon);if err!=nil{t.Fatal(err)}
		defer client.Close()
		stop:=context.AfterFunc(ctx,func(){client.Close()});defer stop()
		if err=client.Connect(ctx);err!=nil{t.Fatal(err)}
		peer=labPeer{k:k,remote:remote,client:client}
	default:t.Fatal("mode must be direct-loopback or public-derp")
	}
	fmt.Printf("SPLIT163_META role=%s path=%s node=%s region=%s revision=%s width=1920 height=1080 codec=lossless warmupsPerScene=%d measuredPerScene=%d physicalDisplayMeasured=false physicalDeviceVerified=false\n",role,path,node,region,split163Revision(),split163Warmup,count)
	if role=="host"{split163Host(t,peer,count,scenes)}else{split163Control(t,peer,count,scenes)}
}

// Public smoke and loopback are both explicitly invoked only by a lab
// workflow. The controller and host run in separate processes. Ephemeral
// public keys and local addresses are omitted from workflow logs.
func TestRelaySplitHosted163(t *testing.T) {
	if os.Getenv("PIGDESK_LAB")!="1"||os.Getenv("PIGDESK_SPLIT163_LAB")!="1"{t.Skip("explicit hosted split lab")}
	exe,err:=os.Executable();if err!=nil{t.Fatal(err)}
	for _,mode:=range []string{"direct-loopback","public-derp"}{
		t.Run(mode,func(t *testing.T){
			ctx,cancel:=context.WithTimeout(context.Background(),155*time.Second);defer cancel()
			node:=""
			if mode=="public-derp"{
				hosts,e:=splitOfficialHosts(ctx);if e!=nil{t.Fatal(e)}
				var nodes []string
				// NYC is the prior reference for the hosted diagnostic.
				for h,r:=range hosts{if r=="nyc"{nodes=append(nodes,h)}}
				sort.Strings(nodes)
				if len(nodes)==0{t.Fatal("official NYC DERP unavailable")}
				node=nodes[0]
			}
			type child struct{
				role string
				cmd *exec.Cmd
				input io.WriteCloser
				handoff chan string
				logs chan []string
			}
			start:=func(role,addr string)*child{
				c:=&child{role:role,cmd:exec.CommandContext(ctx,exe,"-test.run=^TestRelaySplit163$","-test.v","-test.timeout=135s"),handoff:make(chan string,1),logs:make(chan []string,1)}
				for _,v:=range os.Environ(){if !strings.HasPrefix(v,"PIGDESK_SPLIT163_"){c.cmd.Env=append(c.cmd.Env,v)}}
				c.cmd.Env=append(c.cmd.Env,"PIGDESK_SPLIT163_ROLE="+role,"PIGDESK_SPLIT163_MODE="+mode,"PIGDESK_SPLIT163_ADDR="+addr,"PIGDESK_SPLIT163_RELAY="+node,"PIGDESK_SPLIT163_COUNT=20")
				out,e:=c.cmd.StdoutPipe();if e!=nil{t.Fatal(e)}
				c.cmd.Stderr=c.cmd.Stdout
				c.input,e=c.cmd.StdinPipe();if e!=nil{t.Fatal(e)}
				if e=c.cmd.Start();e!=nil{t.Fatal(e)}
				go func(){
					var lines []string
					s:=bufio.NewScanner(out)
					for s.Scan(){
						x:=s.Text()
						if strings.HasPrefix(x,split163KeyPrefix)||strings.HasPrefix(x,split163AddrPrefix){
							x=strings.TrimPrefix(strings.TrimPrefix(x,split163KeyPrefix),split163AddrPrefix)
							select{case c.handoff<-x:default:}
							continue
						}
						lines=append(lines,x)
					}
					c.logs<-lines
				}()
				return c
			}
			var children []*child
			defer func(){
				cancel()
				for _,c:=range children{c.input.Close()}
				for _,c:=range children{if c.cmd.ProcessState==nil{c.cmd.Wait()}}
			}()
			a:=start("host","");children=append(children,a)
			waitHandoff:=func(c *child)string{
				select{
				case x:=<-c.handoff:return x
				case lines:=<-c.logs:
					for _,line:=range lines{t.Log("split",mode,c.role,line)}
					t.Fatal("child exited before handoff",c.role)
				case <-ctx.Done():t.Fatal("child handoff deadline",c.role)
				}
				return ""
			}
			handoff:=waitHandoff(a)
			addr:=""
			if mode=="direct-loopback"{addr=handoff}
			b:=start("control",addr);children=append(children,b)
			if mode=="public-derp"{
				k:=waitHandoff(b)
				if _,e:=fmt.Fprintln(a.input,k);e!=nil{t.Fatal(e)}
				if _,e:=fmt.Fprintln(b.input,handoff);e!=nil{t.Fatal(e)}
			}
			a.input.Close();b.input.Close()
			for _,c:=range children{
				for _,line:=range <-c.logs{t.Log("hosted split163",mode,c.role,line)}
				if e:=c.cmd.Wait();e!=nil{t.Error(c.role,e)}
			}
		})
	}
}

func TestRelaySplitCodec163(t *testing.T) {
	for scene,frames:=range split163Fixture(){
		for _,p:=range frames{
			var w relayWriter
			var sink wireSink
			n,err:=w.bands(&sink,&videoWriter{},p)
			if err!=nil||n!=sink.payload.Len()||n<=0||n>splitLimit{t.Fatal("invalid fixture",n,err)}
			pixels:=make([]byte,len(p.bands.pixels))
			row:=0
			for sink.payload.Len()>0{
				h:=sink.payload.Next(4)
				if len(h)!=4{t.Fatal("truncated wire header")}
				n:=int(h[1])<<16|int(h[2])<<8|int(h[3])
				if n<=0||n>sink.payload.Len(){t.Fatal("truncated wire body")}
				n,err:=splitDecodeStrip(h[0],sink.payload.Next(n),pixels,row,p.width,p.height)
				if err!=nil{t.Fatal(err)}
				row+=n
			}
			if row!=p.height||!bytes.Equal(pixels,p.bands.pixels){t.Fatal("split fixture differs")}
			t.Log("split163 exact",split163Scenes[scene],n)
		}
	}
	values:=[]int64{51000,1,49000,50000,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17}
	q:=split163Quantiles(values)
	if q.p95!=50000||q.max!=51000||q.under50!=19||values[0]!=51000{t.Fatal("invalid nearest rank calculation",q)}
}

// Local to the disposable runner. The artifact contains only the
// one-run public node label. No access to a user network is requested.
func TestPrepareSplit172(t *testing.T){
 if os.Getenv("LAB172")!="prepare"{t.Skip("dedicated runner pair")}
 k:=key.NewNode()
 raw,err:=json.Marshal(k)
 if err!=nil{t.Fatal("one-run identity")}
 var verified key.NodePrivate
 if json.Unmarshal(raw,&verified)!=nil||verified.Public()!=k.Public(){t.Fatal("identity roundtrip")}
 pub,err:=k.Public().MarshalText()
 if err!=nil{t.Fatal(err)}
 if err=os.WriteFile(".one-run-node",raw,0600);err!=nil{t.Fatal(err)}
 if err=os.WriteFile("public-label.txt",append(pub,10),0600);err!=nil{t.Fatal(err)}
}

func probeSplit172(t *testing.T)[]RelayLine{
 t.Helper()
 c:=http.Client{Timeout:8*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 res,e:=c.Get("https://login.tailscale.com/derpmap/default")
 if e!=nil{t.Fatal(e)}
 defer res.Body.Close()
 var dm tailcfg.DERPMap
 if res.StatusCode!=200||json.NewDecoder(io.LimitReader(res.Body,2<<20)).Decode(&dm)!=nil{t.Fatal("official map")}
 rows:=surveyRows(relayLines(&dm),"hkg")
 ctx,stop:=context.WithTimeout(context.Background(),1450*time.Millisecond)
 defer stop()
 scanLines(ctx,rows,measureEndpoint,func(){})
 return rows
}
func saveSplit172(t *testing.T,code []byte,rows []RelayLine){
 t.Helper()
 parts:=strings.Split(string(code),",")
 if len(parts)!=2{t.Fatal("expected two official regions")}
 for i,label:=range []string{".chosen",".backup"}{
  found:=false
  for _,l:=range rows{
   if l.Code==parts[i]&&l.MS>0{found=true;break}
  }
  if !found{t.Fatal("unknown or unavailable region")}
  if err:=os.WriteFile(label,[]byte(parts[i]),0600);err!=nil{t.Fatal(err)}
 }
}
