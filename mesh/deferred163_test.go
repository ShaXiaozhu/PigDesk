package mesh

import(
 "bytes"
 "encoding/binary"
 "io"
 "net"
 "testing"
 "time"
)

func TestDeferredCaptureDeadline163(t *testing.T){
 start:=time.Unix(1,0)
 nominal:=start.Add(time.Second/30)
 completed:=start.Add(3*time.Millisecond)
 ack:=completed.Add(2*time.Millisecond)
 if got:=deferredCaptureDeadline(nominal,completed,true);got.After(ack)||!got.Equal(completed){t.Fatal("unused capture slot still delays full image",got)}
 if got:=deferredCaptureDeadline(nominal,completed,false);!got.Equal(nominal){t.Fatal("custom capture rate ignored",got)}
 if got:=deferredCaptureDeadline(nominal,nominal.Add(time.Second),true);!got.Equal(nominal){t.Fatal("expired capture deadline moved",got)}
 t.Logf("deterministic 30 Hz schedule: old extra wait %v, new 0 (same final ACK)",nominal.Sub(ack))
}

// Exercise the production TCP stream parser/sender with an outstanding
// old image, a rolled-back full update, and exactly one final ACK. The
// wall-clock observation is diagnostic only: the deterministic test above
// proves the removed cadence independent of hosted runner scheduling.
func TestRelayDeferredCapture163(t *testing.T){
 a,b:=net.Pipe()
 defer b.Close()
 b.SetDeadline(time.Now().Add(5*time.Second))
 n:=&Node{configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{a:"pc"}}
 previewed:=make(chan time.Time,1)
 captured:=make(chan time.Time,1)
 var seq int
 go n.stream(a,a,"pc",nil,func(p video)[]byte{
  seq++
  if seq==1{return make([]byte,190062)}
  if p.deferred!=nil{
   *p.deferred=true
   select{case previewed<-time.Now():default:}
   return []byte{}
  }
  select{case captured<-time.Now():default:}
  return []byte{2}
 },func(byte,uint16,uint16){})
 read:=func(size int)[]byte{
  data:=make([]byte,size)
  if _,err:=io.ReadFull(b,data);err!=nil{t.Fatal(err)}
  return data
 }
 greeting:=read(49)
 go b.Write(append(greeting[17:],12,0,0,252,63,10,2,0,0,1))
 if read(1)[0]!=1{t.Fatal("handshake")}
 var delivered time.Time
 for i:=0;i<16;i++{
  head:=binary.BigEndian.Uint32(read(4))
  data:=read(int(head&0xffffff))
  if head>>24!=0{continue}
  if len(data)==190062{
   select{case <-previewed:case <-time.After(3*time.Second):t.Fatal("no speculative capture")}
   select{case <-captured:t.Fatal("capture crossed outstanding frame credit");default:}
   delivered=time.Now()
   if _,err:=b.Write(make([]byte,5));err!=nil{t.Fatal(err)}
  }else if len(data)==1&&data[0]==2{
   if delivered.IsZero(){t.Fatal("missing final ACK")}
   select{
   case at:=<-captured:
    if at.Before(delivered){t.Fatal("capture preceded ACK")}
    t.Logf("final ACK to next full capture=%v, next synthetic frame received=%v",at.Sub(delivered),time.Since(delivered))
   default:t.Fatal("missing full capture")
   }
   return
  }
 }
 t.Fatal("no successor image")
}

func TestRelayRepaintInput163(t *testing.T){
 for _,event:=range []struct{op byte;held,want bool}{
  {0,false,false},{1,false,false},{1,true,true},{2,true,true},{3,false,true},
  {4,false,true},{5,false,true},{6,false,true},{7,false,true},{8,false,false},
  {9,false,true},{10,false,false},{11,true,false},{12,true,false},{13,false,true},
  {14,false,false},{15,false,false},{16,false,false},
 }{if got:=repaintInput(event.op,event.held);got!=event.want{t.Fatal(event,got)}}
}

// A new down event must invalidate an in-flight capture without needing
// the matching mouse-up. The discarded frame cannot consume a credit,
// advance our reference, or permanently consume the preceding input tag.
func TestRelayStalePress163(t *testing.T){
 if list,_:=screens();len(list)>0{
  p,_:=(options{fast:true}).resolve(list,profiles[2])
  if p.width*p.height<480000||p.height<256{t.Skip("display too small for full-band stream")}
 }
 a,b:=net.Pipe()
 defer b.Close()
 b.SetDeadline(time.Now().Add(8*time.Second))
 n:=&Node{configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{a:"pc"}}
 staged:=make(chan struct{},1)
 pressed:=make(chan struct{},1)
 restored:=make(chan struct{},1)
 missing:=make(chan struct{},1)
 var seq int
 go n.stream(a,a,"pc",nil,func(p video)[]byte{
  seq++
  if seq==1{return []byte{1}}
  if seq==2{
   if p.bands==nil||p.bands.stale==nil{missing<-struct{}{};return []byte{3}}
   p.bands.pixels=bytes.Repeat([]byte{224,224,224,255},p.width*p.height)
   p.bands.rollback=func(){restored<-struct{}{}}
   staged<-struct{}{}
   select{case <-pressed:case <-time.After(3*time.Second):return nil}
   return []byte{'P','B'}
  }
  return []byte{2}
 },func(op byte,x,y uint16){if op==2{select{case pressed<-struct{}{}:default:}}})
 read:=func(size int)[]byte{
  data:=make([]byte,size)
  if _,err:=io.ReadFull(b,data);err!=nil{t.Fatal(err)}
  return data
 }
 greeting:=read(49)
 // New negotiated sparse/discard support; the reference remains unchanged
 // until a complete frame actually reaches the controller.
 go b.Write(append(greeting[17:],12,0,0,252,63,12,254,2,0,25,12,254,3,0,25,10,2,0,0,1))
 if read(1)[0]!=1{t.Fatal("handshake")}
 tags:=0
 var cancelled bool
 var begin time.Time
 for i:=0;i<30;i++{
  head:=binary.BigEndian.Uint32(read(4))
  data:=read(int(head&0xffffff))
  switch head>>24{
  case 0:
   if bytes.Equal(data,[]byte{1}){
    // ACK the previous frame and attach an input tag to the next one.
    if _,err:=b.Write([]byte{0,0,0,0,0,131,0,0,0,0,0,42});err!=nil{t.Fatal(err)}
    select{
    case <-staged:
    case <-missing:t.Fatal("discard capability not enabled")
    case <-time.After(3*time.Second):t.Fatal("no staged update")
    }
    begin=time.Now()
    if _,err:=b.Write([]byte{2,0,0,0,0});err!=nil{t.Fatal(err)}
   }else if bytes.Equal(data,[]byte{2}){
    if !cancelled||tags!=2{t.Fatal("missing replacement tag or discard",tags,cancelled)}
    t.Logf("press to replacement synthetic full image=%v",time.Since(begin))
    return
   }
  case 14:
   if !bytes.Equal(data,[]byte{0,42}){t.Fatal("unexpected tag",data)}
   tags++
  case 19:
   if cancelled||tags!=1||!bytes.Equal(data,[]byte{1}){t.Fatal("invalid discard",tags,data)}
   select{case <-restored:case <-time.After(time.Second):t.Fatal("discard did not roll back")}
   cancelled=true
  case 12,13,15,17,18,20,21:
   t.Fatal("sent stale pixels before discard")
  }
 }
 t.Fatal("no replacement full image")
}
