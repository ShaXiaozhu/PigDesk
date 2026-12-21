package mesh
import("net";"encoding/binary";"time";"io")

type profile struct{edge,quality,fps int}
var profiles=[]profile{{960,46,15},{1280,68,18},{1920,86,24},{1280,54,30}}
func(n *Node)AllowSound(v bool){
 n.mu.Lock();defer n.mu.Unlock()
 n.info.AllowSound=v
}

// PD3 extension. No typed packets are sent until the client opts in.
// Plain JPEG packets remain compatible with earlier clients.
func packet(c net.Conn,kind byte,data []byte)error{
 var header [4]byte
 binary.BigEndian.PutUint32(header[:],uint32(len(data)))
 header[0]=kind
 c.SetWriteDeadline(time.Now().Add(10*time.Second))
 if len(data)<=128{
  var small [132]byte
  copy(small[:],header[:]);copy(small[4:],data)
  _,e:=c.Write(small[:4+len(data)]);return e
 }
 if _,e:=c.Write(header[:]);e!=nil{return e}
 _,e:=c.Write(data);return e
}

// display coordinates are physical pixels and may have negative origins.
type display struct{x,y,w,h int}
type video struct{
 profile
 display
 width,height int
 avc,hide,fast,patch,adaptive,atlas bool
 screenPNG bool
 bands *bandFrame
 deferred *bool
 scroll bool
 cursor *[5]byte
 tiles,panCredit bool
}
type options struct{
 width,height,fps,index int
 extended,avc,hide,fast,patch,adaptive bool
}
func (o options)resolve(screens []display,p profile)(video,[]byte){
 if o.fast{
  switch p{
   case profiles[1],profiles[2]:p.fps=30
   case profiles[3]:p.fps=60
  }
 }
 i:=o.index
 if i<0 || i>=len(screens){i=0}
 d:=screens[i]
 w,h:=p.edge,p.edge
 if o.fps>=1&&o.fps<=60&&o.width>=320&&o.width<=3840&&o.height>=180&&o.height<=3840&&o.width*o.height<=8294400{
  w,h,p.fps=o.width,o.height,o.fps
 }
 w=min(w,d.w);h=min(h,d.h)
 if w*d.h>h*d.w{w=h*d.w/d.h}else{h=w*d.h/d.w}
 w=max(w,2);h=max(h,2)
 if o.avc{w &= ^1;h &= ^1}
 v:=video{p,d,w,h,o.avc,o.hide,o.fast,o.patch,o.adaptive,false,false,nil,nil,false,nil,false,false}
 b:=[]byte{byte(len(screens)),byte(i),byte(w>>8),byte(w),byte(h>>8),byte(h),byte(p.fps),0}
 for _,s:=range screens{b=append(b,byte(s.w>>8),byte(s.w),byte(s.h>>8),byte(s.h))}
 return v,b
}
func coord(x uint16,start,size,origin,total int)uint16{
 if total<=1 || size<1{return x}
 pos:=int64(start-origin)*65535+int64(x)*int64(size-1)
 return uint16(max(int64(0),min(int64(65535),pos/int64(total-1))))
}

// Coalesce the header with the first bytes of video. Already-captured
// visual metadata (cursor and layout) may precede an image that is ready
// to write. Frame-local correlation/probe tags follow them. Keep every
// record in the same stream order; never defer standalone control traffic.
const visualPrefixMax=9+76 // cursor + largest layout (16 displays)
const videoPrefixMax=visualPrefixMax+12 // input + probe tag

type videoWriter struct{
 prefix [8196+videoPrefixMax]byte
 pending int
 phase byte
 medium []byte
}
func(w *videoWriter)appendPrefix(kind byte,data []byte,phase byte)bool{
 if phase<=w.phase||w.pending+4+len(data)>videoPrefixMax{return false}
 at:=w.pending
 binary.BigEndian.PutUint32(w.prefix[at:at+4],uint32(len(data)))
 w.prefix[at]=kind
 copy(w.prefix[at+4:],data)
 w.pending+=4+len(data)
 w.phase=phase
 return true
}
func(w *videoWriter)stageVisual(kind byte,data []byte)bool{
 switch kind{
 case 10:
  return len(data)==5&&w.appendPrefix(kind,data,1)
 case 3:
  return len(data)>=12&&len(data)<=72&&(len(data)-8)%4==0&&w.appendPrefix(kind,data,2)
 }
 return false
}
func(w *videoWriter)stage(kind byte,data []byte)bool{
 // Optional visual metadata, then input and probe tags, each at most once.
 switch kind{
 case 14:
  return len(data)==2&&w.appendPrefix(kind,data,3)
 case 16:
  return (len(data)==1||len(data)==2)&&w.appendPrefix(kind,data,4)
 }
 return false
}

// Never hold cursor or layout behind an unencoded strip, compression, or
// an unrelated chat/file packet. Only coalesce an otherwise ready image.
func readyVisualPrefix(p video,kind byte,size int,compact bool,post []byte)bool{
 if size<=0||post!=nil||p.bands!=nil&&len(p.bands.pixels)>0{return false}
 return !compact||(kind!=8&&kind!=9&&kind!=11)||size<3072||size>2097152
}
func(w *videoWriter)send(c net.Conn,kind byte,data []byte)error{
 return w.sendFrame(c,kind,data,false)
}
func(w *videoWriter)sendFrame(c net.Conn,kind byte,data []byte,wholeBand bool)error{
 at:=w.pending
 w.pending=0
 w.phase=0
 // Common desktop strips fit in a single bounded write. Preserve the
 // smaller 8 KiB lead on larger images instead of delaying their start.
 buf:=w.prefix[:]
 n:=min(8192,len(data))
 if wholeBand&&len(data)>8192&&len(data)<=32768{
  if w.medium==nil{w.medium=make([]byte,32772+videoPrefixMax)}
  buf=w.medium
  copy(buf[:at],w.prefix[:at])
  n=len(data)
 }
 binary.BigEndian.PutUint32(buf[at:at+4],uint32(len(data)))
 buf[at]=kind
 copy(buf[at+4:at+4+n],data[:n])
 c.SetWriteDeadline(time.Now().Add(10*time.Second))
 lead:=buf[:at+4+n]
 if sent,err:=c.Write(lead);err!=nil{return err}else if sent!=len(lead){return io.ErrShortWrite}
 if n==len(data){return nil}
 sent,err:=c.Write(data[n:])
 if err==nil&&sent!=len(data)-n{return io.ErrShortWrite}
 return err
}
