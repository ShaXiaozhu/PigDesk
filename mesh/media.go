package mesh
import("net";"encoding/binary";"time")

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
 cursor *[5]byte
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
 v:=video{p,d,w,h,o.avc,o.hide,o.fast,o.patch,o.adaptive,false,nil}
 b:=[]byte{byte(len(screens)),byte(i),byte(w>>8),byte(w),byte(h>>8),byte(h),byte(p.fps),0}
 for _,s:=range screens{b=append(b,byte(s.w>>8),byte(s.w),byte(s.h>>8),byte(s.h))}
 return v,b
}
func coord(x uint16,start,size,origin,total int)uint16{
 if total<=1 || size<1{return x}
 pos:=int64(start-origin)*65535+int64(x)*int64(size-1)
 return uint16(max(int64(0),min(int64(65535),pos/int64(total-1))))
}

// Coalesce the header with the first bytes of video. A separate four-byte
// write can otherwise leave the receiver waiting for a second TCP segment.
type videoWriter struct{ prefix [8196]byte }
func(w *videoWriter)send(c net.Conn,kind byte,data []byte)error{
 binary.BigEndian.PutUint32(w.prefix[:4],uint32(len(data)))
 w.prefix[0]=kind
 n:=copy(w.prefix[4:],data)
 c.SetWriteDeadline(time.Now().Add(10*time.Second))
 if _,err:=c.Write(w.prefix[:4+n]);err!=nil{return err}
 if n==len(data){return nil}
 _,err:=c.Write(data[n:]);return err
}

// Shrink only adaptive, non-recording JPEG streams. Keep the physical
// display coordinates unchanged and advertise the exact encoded dimensions.
func scaleMotion(p *video,layout []byte,level int){
 if !p.patch||!p.adaptive||p.avc||level<1||p.width<640||p.height<360{return}
 factor:=[]int{100,85,70,55}[min(3,level)]
 w:=max(640,p.width*factor/100)
 h:=max(360,p.height*factor/100)
 if w*p.height>h*p.width{h=w*p.height/p.width}else{w=h*p.width/p.height}
 if w>=p.width||h>=p.height{return}
 p.width,p.height=w,h
 binary.BigEndian.PutUint16(layout[2:4],uint16(w))
 binary.BigEndian.PutUint16(layout[4:6],uint16(h))
}
