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
 if _,e:=c.Write(header[:]);e!=nil{return e}
 _,e:=c.Write(data);return e
}
