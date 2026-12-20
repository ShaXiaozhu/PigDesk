package mesh

import (
	"bufio"
	"bytes"
	"context"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"image"
	"image/draw"
	"image/png"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"tailscale.com/derp/derphttp"
	"tailscale.com/net/netmon"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
)

// Independent processes, independent sockets, fresh keys. This lab sends
// only synthetic editor pixels: no account, user tailnet, desktop or ADB
// network tunnel. The operator exchanges ONLY the ephemeral public keys.
const splitLimit = 600000
const splitKeyPrefix = "SPLIT162_KEY "

func splitOfficialHosts(ctx context.Context) (map[string]string, error) {
	client := &http.Client{
		Timeout: 8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://login.tailscale.com/derpmap/default", nil)
	if err != nil { return nil, err }
	res, err := client.Do(req)
	if err != nil { return nil, err }
	defer res.Body.Close()
	if res.StatusCode != 200 { return nil, fmt.Errorf("official map status %d", res.StatusCode) }
	var dm tailcfg.DERPMap
	if err = json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&dm); err != nil { return nil, err }
	hosts := make(map[string]string)
	for _, line := range relayLines(&dm) {
		for _, ep := range line.endpoints {
			if publicDERP.MatchString(ep.host) { hosts[ep.host] = line.Code }
		}
	}
	return hosts, nil
}

func splitFixture() [2]video {
	p := [2]video{editorVideo(), editorVideo()}
	for i := range p {
		p[i].bands.force, p[i].bands.ink, p[i].bands.lead = true, true, true
		p[i].bands.planar, p[i].bands.vertical, p[i].bands.fastMasks = true, true, true
	}
	for i := 0; i < len(p[1].bands.pixels); i += 4 {
		for j := 0; j < 3; j++ { p[1].bands.pixels[i+j] ^= 255 }
	}
	return p
}

func splitHost(t *testing.T, peer labPeer, count int, p [2]video) {
	var r relayWriter
	for i := 0; i <= count; {
		req, err := peer.read()
		if err != nil { t.Fatal(err) }
		if bytes.Equal(req, []byte("hello162")) {
			if err = peer.send([]byte("ready162")); err != nil { t.Fatal(err) }
			continue
		}
		if !bytes.Equal(req, []byte{'R', byte(i)}) { t.Fatal("unexpected synthetic request") }
		sink := &labStream{peer: peer}
		start := time.Now()
		p[i%2].bands.encode = 0
		n, err := r.bands(sink, &videoWriter{}, p[i%2])
		if err != nil || n != sink.payload.Len() || n <= 0 || n > splitLimit {
			t.Fatal("invalid synthetic production frame", n, err)
		}
		var end [4]byte
		binary.BigEndian.PutUint32(end[:], uint32(n))
		if err = peer.send(end[:]); err != nil { t.Fatal(err) }
		fmt.Printf("SPLIT162_HOST frame=%d bytes=%d encodeUs=%d encodeAndSendUs=%d\n", i, n,
			p[i%2].bands.encode.Microseconds(), time.Since(start).Microseconds())
		i++
	}
	// Wait for the controller's verified final decode before disconnecting.
	done, err := peer.read()
	if err != nil || !bytes.Equal(done, []byte("done162")) { t.Fatal("controller did not finish", err) }
}

type splitSample struct {
	firstPacket, firstStrip, endMarker, fullDecode int64
	bytes int
}

// Decode complete production packets as they arrive. The timing is from
// the controller's monotonic clock only; no synchronization between sites
// is needed. End-marker receipt can include inline decoding of prior strips,
// and fullDecode is NOT screen rendering/present latency.
func splitReadFrame(peer interface{read() ([]byte,error)}, p video, start time.Time) (sample splitSample, err error) {
	var pending []byte
	expected := p.bands.pixels
	pixels := make([]byte, len(expected))
	offset, row := 0, 0
	for {
		b, e := peer.read()
		if e != nil { return sample, e }
		now := time.Since(start).Microseconds()
		if bytes.Equal(b, []byte("ready162")) { continue } // queued hello reply
		if len(b) < 4 || int(binary.BigEndian.Uint32(b)) != offset || offset+len(b)-4 > splitLimit {
			return sample, fmt.Errorf("invalid split offset or frame size")
		}
		if len(b) == 4 {
			sample.endMarker = now
			break
		}
		if offset == 0 { sample.firstPacket = now }
		offset += len(b)-4
		pending = append(pending, b[4:]...)
		for len(pending) >= 4 {
			n := int(pending[1])<<16 | int(pending[2])<<8 | int(pending[3])
			if n < 4 || n > splitLimit {
				return sample, fmt.Errorf("expected exact RGB production strip")
			}
			if n > len(pending)-4 { break }
			data := pending[4:4+n]
			h, e := splitDecodeStrip(pending[0], data, pixels, row, p.width, p.height)
			if e != nil { return sample, e }
			if row == 0 { sample.firstStrip = time.Since(start).Microseconds() }
			row += h
			pending = pending[4+n:]
		}
	}
	sample.fullDecode = time.Since(start).Microseconds()
	sample.bytes = offset
	// Pixel verification is deliberately outside the timing.
	if len(pending) != 0 || row != p.height || !bytes.Equal(pixels, expected) {
		return sample, fmt.Errorf("synthetic full-frame pixel mismatch")
	}
	return sample, nil
}

// Accept only pixel-exact production strip modes. A future change from
// Ink to a compact PNG remains measurable; a JPEG or a missing row fails.
func splitDecodeStrip(kind byte, data, pixels []byte, row, w, height int) (int, error) {
	if kind == 13 {
		if len(data) < 5 { return 0, fmt.Errorf("truncated compressed packet") }
		n := int(data[1])<<16 | int(data[2])<<8 | int(data[3])
		if n <= 0 || n > 2<<20 { return 0, fmt.Errorf("packed strip exceeds bound") }
		kind = data[0]
		z, err := zlib.NewReader(bytes.NewReader(data[4:]))
		if err != nil { return 0, err }
		data, err = io.ReadAll(io.LimitReader(z,int64(n)+1))
		z.Close()
		if err != nil || len(data) != n { return 0, fmt.Errorf("invalid packed strip length") }
	}
	if len(data)<4 || int(binary.BigEndian.Uint16(data[:2]))!=row || row>=height {
		return 0,fmt.Errorf("invalid strip position")
	}
	if kind==20 {
		if len(data)<11 || int(binary.BigEndian.Uint16(data[2:4]))!=w { return 0,fmt.Errorf("invalid Ink width") }
		h:=int(binary.BigEndian.Uint16(data[4:6]))
		if h<1 || h>height-row { return 0,fmt.Errorf("invalid Ink height") }
		if !DecodeInk(data,pixels[row*w*4:(row+h)*w*4]) { return 0,fmt.Errorf("Ink decode failed") }
		return h,nil
	}
	if kind==12 {
		cfg,err:=png.DecodeConfig(bytes.NewReader(data[2:]))
		if err!=nil || cfg.Width!=w || cfg.Height<1 || cfg.Height>height-row { return 0,fmt.Errorf("expected exact PNG fallback") }
		img,err:=png.Decode(bytes.NewReader(data[2:]))
		if err!=nil { return 0,err }
		dst:=&image.RGBA{Pix:pixels[row*w*4:(row+cfg.Height)*w*4],Stride:w*4,Rect:image.Rect(0,0,w,cfg.Height)}
		draw.Draw(dst,dst.Bounds(),img,img.Bounds().Min,draw.Src)
		return cfg.Height,nil
	}
	return 0,fmt.Errorf("unexpected non-independent strip kind %d",kind)
}

func splitControl(t *testing.T, peer labPeer, count int, p [2]video) {
	// Start after both processes are connected. Retries of a tiny hello
	// tolerate the counterpart connecting a little later; no frame retries.
	stop := make(chan struct{})
	sent := make(chan error, 1)
	go func() {
		tick := time.NewTicker(750 * time.Millisecond)
		defer tick.Stop()
		for {
			if err := peer.send([]byte("hello162")); err != nil { sent <- err; return }
			select {
			case <-stop: sent <- nil; return
			case <-tick.C:
			}
		}
	}()
	got, err := peer.read()
	close(stop)
	sendErr := <-sent
	if err != nil || sendErr != nil || !bytes.Equal(got, []byte("ready162")) {
		t.Fatal("independent endpoints did not handshake", err, sendErr)
	}
	var first, strip, full []int64
	for i := 0; i <= count; i++ {
		start := time.Now()
		if err = peer.send([]byte{'R', byte(i)}); err != nil { t.Fatal(err) }
		s, err := splitReadFrame(peer, p[i%2], start)
		if err != nil { t.Fatal(err) }
		fmt.Printf("SPLIT162_FRAME frame=%d warmup=%t bytes=%d firstPacketUs=%d firstStripDecodedUs=%d endMarkerUs=%d fullDecodedUs=%d pixelExact=true\n",
			i, i == 0, s.bytes, s.firstPacket, s.firstStrip, s.endMarker, s.fullDecode)
		if i == 0 { continue }
		first, strip, full = append(first,s.firstPacket), append(strip,s.firstStrip), append(full,s.fullDecode)
	}
	if err = peer.send([]byte("done162")); err != nil { t.Fatal(err) }
	quantiles := func(a []int64) (int64,int64) {
		sort.Slice(a,func(i,j int)bool{return a[i]<a[j]})
		return (a[(len(a)-1)/2]+a[len(a)/2])/2, a[(95*len(a)+99)/100-1]
	}
	a,b := quantiles(first); c,d := quantiles(strip); e,f := quantiles(full)
	fmt.Printf("SPLIT162_RESULT samples=%d firstPacketMedianUs=%d firstPacketP95Us=%d firstStripMedianUs=%d firstStripP95Us=%d fullDecodedMedianUs=%d fullDecodedP95Us=%d pixelExact=true\n",
		count,a,b,c,d,e,f)
}

func TestRelaySplit162(t *testing.T) {
	role := os.Getenv("PIGDESK_SPLIT_ROLE")
	if role == "" { t.Skip("run the split endpoint lab explicitly") }
	if role != "host" && role != "control" { t.Fatal("role must be host or control") }
	count := 8
	if v := os.Getenv("PIGDESK_SPLIT_COUNT"); v != "" {
		var err error
		count, err = strconv.Atoi(v)
		if err != nil || count < 3 || count > 16 { t.Fatal("3..16 measured frames only") }
	}
	host := os.Getenv("PIGDESK_SPLIT_RELAY")
	if !publicDERP.MatchString(host) { t.Fatal("specify an official public DERP hostname") }
	k := key.NewNode()
	public, err := k.Public().MarshalText()
	if err != nil { t.Fatal(err) }
	fmt.Println(splitKeyPrefix + string(public))
	fmt.Println("Paste counterpart ephemeral public key and press Enter:")
	reader := bufio.NewReader(io.LimitReader(os.Stdin, 256))
	line, err := reader.ReadString('\n')
	if err != nil { t.Fatal("read counterpart key", err) }
	var remote key.NodePublic
	if err = remote.UnmarshalText([]byte(strings.TrimSpace(line))); err != nil || remote == k.Public() || remote == (key.NodePublic{}) {
		t.Fatal("invalid counterpart ephemeral key")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	hosts, err := splitOfficialHosts(ctx)
	if err != nil { t.Fatal("cannot authenticate official relay map", err) }
	if _, ok := hosts[host]; !ok { t.Fatal("host not in current official relay map") }
	p := splitFixture() // before connection and timing
	mon := netmon.NewStatic()
	defer mon.Close()
	client, err := derphttp.NewClient(k, "https://"+host+"/derp", logger.Discard, mon)
	if err != nil { t.Fatal(err) }
	defer client.Close()
	stop := context.AfterFunc(ctx,func(){client.Close()})
	defer stop()
	if err = client.Connect(ctx); err != nil { t.Fatal("DERP connection", err) }
	peer := labPeer{k:k,remote:remote,client:client}
	fmt.Printf("SPLIT162_CONNECTED role=%s relay=%s region=%s source=operator-designated count=%d\n", role,host,hosts[host],count)
	if role == "host" { splitHost(t, peer, count, p) } else { splitControl(t, peer, count, p) }
}

// Two children really connect independently to public DERP. This is a
// hosted-process smoke, not a claim of two physical sites or of a mobile
// carrier path. Avoid printing either ephemeral key into CI logs.
func TestRelaySplitHosted162(t *testing.T) {
	if os.Getenv("PIGDESK_LAB")!="1" || (os.Getenv("PIGDESK_SPLIT_LAB")!="1" && os.Getenv("GITHUB_REF_NAME")!="test/relay-162") {
		t.Skip("explicit hosted split relay lab")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	hosts, err := splitOfficialHosts(ctx)
	if err != nil { t.Fatal(err) }
	var candidates []string
	for h,r := range hosts { if r == "nyc" { candidates = append(candidates,h) } }
	sort.Strings(candidates)
	if len(candidates)==0 { t.Fatal("official NYC DERP unavailable") }
	exe, err := os.Executable()
	if err != nil { t.Fatal(err) }
	type child struct {
		role string
		cmd *exec.Cmd
		in io.WriteCloser
		key chan string
		logs chan []string
	}
	start := func(role string) *child {
		c := &child{role:role, cmd:exec.CommandContext(ctx,exe,"-test.run=^TestRelaySplit162$","-test.v","-test.timeout=110s"),
			key:make(chan string,1), logs:make(chan []string,1)}
		// Do not inherit a manual role/relay/count from the parent process.
		for _,v := range os.Environ() {
			if !strings.HasPrefix(v,"PIGDESK_SPLIT_") { c.cmd.Env=append(c.cmd.Env,v) }
		}
		c.cmd.Env=append(c.cmd.Env,"PIGDESK_SPLIT_ROLE="+role,"PIGDESK_SPLIT_RELAY="+candidates[0],"PIGDESK_SPLIT_COUNT=4")
		out, e := c.cmd.StdoutPipe(); if e != nil { t.Fatal(e) }
		c.cmd.Stderr=c.cmd.Stdout // same pipe
		c.in,e=c.cmd.StdinPipe();if e!=nil{t.Fatal(e)}
		if e=c.cmd.Start();e!=nil{t.Fatal(e)}
		go func() {
			var logs []string
			scanner:=bufio.NewScanner(out)
			for scanner.Scan(){
				s:=scanner.Text()
				if strings.HasPrefix(s,splitKeyPrefix){
					select{case c.key<-strings.TrimPrefix(s,splitKeyPrefix):default:}
					continue
				}
				logs=append(logs,s)
			}
			c.logs<-logs
		}()
		return c
	}
	a,b:=start("host"),start("control")
	defer func(){cancel();a.in.Close();b.in.Close()}()
	for _,pair:=range [][2]*child{{a,b},{b,a}} {
		select {
		case k:=<-pair[1].key:
			if _,err=fmt.Fprintln(pair[0].in,k);err!=nil{t.Fatal(err)}
			pair[0].in.Close()
		case <-ctx.Done():t.Fatal("counterpart key deadline")
		}
	}
	for _,c:=range []*child{a,b} {
		// Complete pipe reads before waiting on the child.
		logs:=<-c.logs
		for _,s:=range logs{t.Log("hosted split",c.role,s)}
		if err=c.cmd.Wait();err!=nil{t.Error(c.role,err)}
	}
}

// Verify the synthetic workload and decoding independent of public service
// availability. Both alternating screens must be exact regardless of which
// independent lossless strip kind the production encoder chooses.
func TestRelaySplitCodec162(t *testing.T) {
	p := splitFixture()
	var r relayWriter
	for _, frame := range p {
		var sink wireSink
		n, err := r.bands(&sink, &videoWriter{}, frame)
		if err != nil || n <= 0 || n > splitLimit || n != sink.payload.Len() { t.Fatal("invalid fixture",n,err) }
		pixels := make([]byte,len(frame.bands.pixels))
		row := 0
		for sink.payload.Len() > 0 {
			head := sink.payload.Next(4)
			if len(head) != 4 { t.Fatal("short wire header") }
			length := int(head[1])<<16 | int(head[2])<<8 | int(head[3])
			if length < 1 || length > sink.payload.Len() { t.Fatal("short wire body") }
			h, e := splitDecodeStrip(head[0],sink.payload.Next(length),pixels,row,frame.width,frame.height)
			if e != nil { t.Fatal(e) }
			row += h
		}
		if row != frame.height || !bytes.Equal(pixels,frame.bands.pixels) { t.Fatal("split fixture differs from original pixels") }
		t.Log("split codec exact synthetic full frame",n,"bytes")
	}
}
