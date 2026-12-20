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
 n:=deliveryNotice{now.Add(400*time.Millisecond),0,65}
 if g.advance(&w,n){t.Fatal("unbanded")}
 w.slots[0].banded=true
 for _,bad:=range []deliveryNotice{{now,0,65},{now.Add(time.Second),0,65},{n.at,0,200},{n.at,0,10},{n.at,0,0}}{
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
 t.Run("legacy",func(t *testing.T){progressStream(t,false)})
 t.Run("long_path",func(t *testing.T){progressStream(t,true)})
}
func progressStream(t *testing.T,long bool){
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
  if long&&pieces==3{
   time.Sleep(1718*time.Millisecond)
   sent=time.Now()
   if _,err:=b.Write([]byte{12,252,byte(size/2048),20,25});err!=nil{t.Fatal(err)}
  }
  if !long&&pieces==5{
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

func TestRelayLongPath(t *testing.T){
 start:=time.Now()
 g:=linkGuard{enabled:true,relay:true,level:3}
 var w frameWindow
 w.push(0,190870,true,start)
 w.slots[0].banded=true
 at:=start.Add(1718*time.Millisecond)
 for _,bad:=range []deliveryNotice{{at,0,51},{at,90,51},{at,20,14},{at,10,120},{start.Add(7*time.Second),10,51}}{
  if g.advance(&w,bad){t.Fatal("unsafe progress",bad)}
 }
 n:=deliveryNotice{at,30,51}
 w.motion.cool=1
 if g.advance(&w,n){t.Fatal("cooldown")}
 w.motion.cool=0
 if !g.advance(&w,n)||w.count!=1||g.advance(&w,n){t.Fatal("long path overlap")}
 t.Log("1718 ms simulated progress, 120 ms receive span: one overlap, original ACK outstanding")
}

// v161 full text refreshes are often only 34 KiB. On a long route these
// used to wait for the entire ACK despite a timed delivery report.
func TestRelayCompactProgress162(t *testing.T){
 now:=time.Now()
 var w frameWindow
 w.push(0,34265,true,now)
 w.slots[0].banded=true
 g:=linkGuard{enabled:true,relay:true,level:3}
 at:=now.Add(500*time.Millisecond)
 for _,bad:=range []deliveryNotice{{at,0,11},{at,31,11},{at,12,9},{at,12,17},{now.Add(2500*time.Millisecond),12,11}}{
  if g.advance(&w,bad){t.Fatal("unsafe compact progress",bad)}
 }
 n:=deliveryNotice{at,12,11}
 if !g.drain(&w){t.Fatal("expected compact frame ACK gate")}
 w.motion.cool=2
 if g.advance(&w,n){t.Fatal("decoder stalled")}
 w.motion.cool=0
 w.congested=true
 if g.advance(&w,n){t.Fatal("growing queue")}
 w.congested=false
 if !g.advance(&w,n)||!w.slots[0].advanced||w.count!=1||g.advance(&w,n){t.Fatal("must spend a single non-retiring credit")}
 w.push(0,34265,true,at)
 if !g.drain(&w)||g.advance(&w,n){t.Fatal("must bound successor count")}
 t.Log("compact 34265-byte frame: one successor after 22 KiB / 48 ms delivery evidence; final ACK withheld")
}
