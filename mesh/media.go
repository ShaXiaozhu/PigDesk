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

// Coalesce the header with the first bytes of video. The two optional
// six-byte frame-local records (input correlation and refresh probe)
// can also share this ordered write. They still precede the first image
// packet in the byte stream and never consume either a video credit or a
// decoder reference. Never hold unrelated control traffic here.
type videoWriter struct{
 prefix [8196+12]byte
 pending int
 medium []byte
}
func(w *videoWriter)stage(kind byte,data []byte)bool{
 // The only valid sequence is optional input tag followed by optional
 // probe tag, each once for the next attempted frame.
 if kind==14{
  if len(data)!=2||w.pending!=0{return false}
 }else if kind==16{
  if (len(data)!=1&&len(data)!=2)||(w.pending!=0&&(w.pending!=6||w.prefix[0]!=14)){return false}
 }else{return false}
 at:=w.pending
 binary.BigEndian.PutUint32(w.prefix[at:at+4],uint32(len(data)))
 w.prefix[at]=kind
 copy(w.prefix[at+4:],data)
 w.pending+=4+len(data)
 return true
}
func(w *videoWriter)send(c net.Conn,kind byte,data []byte)error{
 return w.sendFrame(c,kind,data,false)
}
func(w *videoWriter)sendFrame(c net.Conn,kind byte,data []byte,wholeBand bool)error{
 at:=w.pending
 w.pending=0
 // Common desktop strips fit in a single bounded write. Preserve the
 // smaller 8 KiB lead on larger images instead of delaying their start.
 buf:=w.prefix[:]
 n:=min(8192,len(data))
 if wholeBand&&len(data)>8192&&len(data)<=32768{
  if w.medium==nil{w.medium=make([]byte,32772+12)}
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
