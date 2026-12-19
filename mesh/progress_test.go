package mesh

import (
 "encoding/binary"
 "io"
 "net"
 "testing"
 "time"
)

func TestRelayProgressLimits(t *testing.T){
 now:=time.Now()
 var w frameWindow
 w.push(0,240*1024,true,now)
 g:=linkGuard{enabled:true,relay:true,level:2}
 n:=deliveryNotice{now.Add(400*time.Millisecond),65}
 if g.advance(&w,n){t.Fatal("unbanded")}
 w.slots[0].banded=true
 for _,bad:=range []deliveryNotice{{now,65},{now.Add(time.Second),65},{n.at,200},{n.at,10},{n.at,0}}{
  if g.advance(&w,bad){t.Fatal("accepted unsafe sample",bad)}
 }
 w.congested=true
 if g.advance(&w,n){t.Fatal("growing queue")}
 w.congested=false
 g.level=3
 if g.advance(&w,n){t.Fatal("stalled path")}
 g.level=2
 if !g.advance(&w,n)||w.count!=1||g.advance(&w,n){t.Fatal("progress spent or duplicated ACK")}
 w.push(0,240*1024,true,now)
 w.slots[0].advanced=false
 if g.advance(&w,n){t.Fatal("third queued frame")}
}

// Keep the final ACK withheld. The identical stream must permit a second
// real capture after progress but must not open an unbounded video window.
func TestRelayProgressStream(t *testing.T){
 d,_:=screens()
 if len(d)>0&&(d[0].w!=1920||d[0].h!=1080){t.Skip("fixed 1080p fixture")}
 img:=editorFixture()
 a,b:=net.Pipe()
 defer b.Close()
 b.SetDeadline(time.Now().Add(6*time.Second))
 n:=&Node{configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{a:"pc"}}
 go n.stream(a,a,"pc",nil,func(p video)[]byte{
  if p.deferred!=nil{*p.deferred=true;return []byte{}}
  if p.bands==nil||p.width!=1920||p.height!=1080{return []byte{1}}
  p.bands.pixels=img.Pix
  return []byte{'P','B'}
 },func(byte,uint16,uint16){})
 read:=func(size int)[]byte{
  data:=make([]byte,size)
  if _,err:=io.ReadFull(b,data);err!=nil{t.Fatal(err)}
  return data
 }
 greeting:=read(49)
 go b.Write(append(greeting[17:],12,0,0,252,63,10,2,0,0,1))
 if read(1)[0]!=1{t.Fatal("handshake")}
 size,pieces:=0,0
 var sent time.Time
 for i:=0;i<32;i++{
  header:=binary.BigEndian.Uint32(read(4))
  data:=read(int(header&0xffffff))
  if header>>24==0{b.Write(make([]byte,5));continue}
  if header>>24!=12&&header>>24!=13{continue}
  pieces++
  size+=len(data)+4
  if pieces==5{
   sent=time.Now()
   if _,err:=b.Write([]byte{12,253,byte(size/2048),0,25});err!=nil{t.Fatal(err)}
  }
  if pieces==9{
   t.Logf("progress ahead of final ACK: next first band after %v",time.Since(sent))
   return
  }
 }
 t.Fatal("no second frame")
}
