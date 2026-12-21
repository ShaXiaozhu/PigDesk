package mesh

import (
 "bytes"
 "encoding/binary"
 "io"
 "net"
 "sort"
 "testing"
 "time"
)

// The same image/control bytes are eligible only when all pixels are
// already encoded. In particular a full-band marker is NOT a ready image.
func TestRelayReadyVisualPrefix163(t *testing.T){
 var p video
 p.bands=&bandFrame{}
 for _,test:=range []struct{kind byte; size int; compact bool;post []byte;want bool}{
  {0,1,false,nil,true},{4,65537,true,nil,true},
  {8,3071,true,nil,true},{9,3072,true,nil,false},{11,2097152,true,nil,false},
  {11,2097153,true,nil,true},{8,3072,false,nil,true},
  {0,0,false,nil,false},{0,1,false,[]byte{1},false},
 }{
  if got:=readyVisualPrefix(p,test.kind,test.size,test.compact,test.post);got!=test.want{t.Fatal(test,got)}
 }
 p.bands.pixels=make([]byte,4)
 if readyVisualPrefix(p,0,2,false,nil){t.Fatal("unencoded band metadata held")}
}

// Model each writer invocation with a fixed local dispatch pause. This
// deliberately is not a network measurement and cannot establish 50 ms
// physical latency. Count exact wire bytes and report observed A/B delays.
type visualPauseSink163 struct{
 wireSink
 pause time.Duration
 start time.Time
 videoOffset int
 first time.Duration
}
func(s *visualPauseSink163)Write(b []byte)(int,error){
 if s.pause>0{time.Sleep(s.pause)}
 n,e:=s.wireSink.Write(b)
 if s.first==0&&s.payload.Len()>s.videoOffset{s.first=time.Since(s.start)}
 return n,e
}
func visualPair163(t *testing.T,size int,arrow,layout bool,pause time.Duration)(time.Duration,time.Duration){
 t.Helper()
 cursor:=[5]byte{1,2,3,4,5}
 bounds:=make([]byte,72)
 bounds[0]=16
 tag:=[2]byte{0,42}
 data:=bytes.Repeat([]byte{42},size)
 offset:=10 // input tag(6) + image header(4)
 if arrow{offset+=9}
 if layout{offset+=76}
 a:=visualPauseSink163{pause:pause,videoOffset:offset}
 b:=visualPauseSink163{pause:pause,videoOffset:offset}
 var old,next videoWriter
 a.start=time.Now()
 if arrow{if e:=packet(&a,10,cursor[:]);e!=nil{t.Fatal(e)}}
 if layout{if e:=packet(&a,3,bounds);e!=nil{t.Fatal(e)}}
 if !old.stage(14,tag[:]){t.Fatal("baseline tag")}
 if e:=old.send(&a,0,data);e!=nil{t.Fatal(e)}
 b.start=time.Now()
 if arrow&&!next.stageVisual(10,cursor[:]){t.Fatal("cursor")}
 if layout&&!next.stageVisual(3,bounds){t.Fatal("layout")}
 if !next.stage(14,tag[:]){t.Fatal("tag")}
 if e:=next.send(&b,0,data);e!=nil{t.Fatal(e)}
 previousCalls:=b.calls
 if arrow{previousCalls++}
 if layout{previousCalls++}
 expected:=1
 if size>8192{expected=2}
 if a.calls!=previousCalls||b.calls!=expected||!bytes.Equal(a.payload.Bytes(),b.payload.Bytes())||next.pending!=0||next.phase!=0{
  t.Fatal("visual bytes, bounded leading write or order changed",size,arrow,layout,a.calls,b.calls)
 }
 return a.first,b.first
}
func TestRelayReadyVisualWire163(t *testing.T){
 for _,size:=range []int{1,8192,8193,32768,65537}{
  for _,mode:=range []uint8{0,1,2,3}{visualPair163(t,size,mode&1!=0,mode&2!=0,0)}
 }
 var w videoWriter
 if w.stageVisual(10,make([]byte,4))||w.stageVisual(3,make([]byte,11))||w.stageVisual(3,make([]byte,76))||w.stageVisual(2,make([]byte,4)){
  t.Fatal("invalid metadata")
 }
 if !w.stageVisual(10,make([]byte,5))||w.stageVisual(10,make([]byte,5))||!w.stageVisual(3,make([]byte,72))||w.stageVisual(3,make([]byte,12))||!w.stage(14,[]byte{0,1})||!w.stage(16,[]byte{1,1})||w.stageVisual(10,make([]byte,5))||w.stage(14,[]byte{0,2}){
  t.Fatal("unsafe metadata ordering")
 }
 // Fail part-way through a fully populated prefix. Reuse cannot leak the
 // unsent visual metadata into any later attempted frame.
 s:=prefixShortWriter{shortAt:1}
 if e:=w.send(&s,0,make([]byte,65537));e!=io.ErrShortWrite||w.pending!=0||w.phase!=0{t.Fatal("short write",e)}
 var clean wireSink
 if e:=w.send(&clean,0,[]byte{1});e!=nil||!bytes.Equal(clean.payload.Bytes(),[]byte{0,0,0,1,1}){t.Fatal("leaked metadata",e)}
 var old,new []time.Duration
 const pause=2*time.Millisecond
 for i:=0;i<12;i++{a,b:=visualPair163(t,32768,true,true,pause);old=append(old,a);new=append(new,b)}
 sort.Slice(old,func(i,j int)bool{return old[i]<old[j]})
 sort.Slice(new,func(i,j int)bool{return new[i]<new[j]})
 t.Logf("visual_prefix163 identical 32768-byte image + cursor/layout/tag; local 2ms/write dispatch model, first image median %v -> %v; exact write count 4 -> 2; NOT a network or panel metric",old[len(old)/2],new[len(new)/2])
}

// Observe actual production stream writes as well as the parsed record
// order. The cursor-only capture that follows an image must still be a
// standalone record and must not wait for another nonempty capture.
type visualObservedConn163 struct{
 net.Conn
 writes chan []byte
}
func(c *visualObservedConn163)Write(data []byte)(int,error){
 select{case c.writes<-bytes.Clone(data):default:}
 return c.Conn.Write(data)
}
func TestRelayReadyVisualStream163(t *testing.T){
 for _,post:=range []bool{false,true}{
  name:="no-post"
  if post{name="post-preserved"}
  t.Run(name,func(t *testing.T){
   a,b:=net.Pipe()
   defer b.Close()
   b.SetDeadline(time.Now().Add(5*time.Second))
   host:=&visualObservedConn163{Conn:a,writes:make(chan []byte,32)}
   n:=&Node{configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{host:"pc"}}
   if post{n.outbox=[][]byte{[]byte("notice")}}
   captures:=0
   go n.stream(host,host,"pc",nil,func(p video)[]byte{
    captures++
    if p.cursor==nil{return nil}
    *p.cursor=[5]byte{1,0,byte(captures),0,3}
    if captures==1{return []byte{99}}
    return []byte{}
   },func(byte,uint16,uint16){})
   read:=func(size int)[]byte{
    data:=make([]byte,size)
    if _,e:=io.ReadFull(b,data);e!=nil{t.Fatal(e)}
    return data
   }
   greeting:=read(49)
   go b.Write(append(greeting[17:],12,0,0,188,63,10,2,0,0,1))
   if read(1)[0]!=1{t.Fatal("handshake")}
   var first,kinds []byte
   for i:=0;i<12;i++{
    h:=binary.BigEndian.Uint32(read(4));kind:=byte(h>>24);data:=read(int(h&0xffffff))
    if kind==2{continue}
    kinds=append(kinds,kind)
    if kind==0{
     if !bytes.Equal(data,[]byte{99}){t.Fatal("image bytes changed")}
     if _,e:=b.Write(make([]byte,5));e!=nil{t.Fatal(e)}
    }
    if kind==10{
     if len(first)==0{first=bytes.Clone(data)}else{break}
    }
   }
   expected:=[]byte{10,3,0,10}
   if post{expected=[]byte{10,3,5,0,10}}
   if !bytes.Equal(kinds,expected)||!bytes.Equal(first,[]byte{1,0,1,0,3}){t.Fatal("record ordering",kinds,expected)}
   // Handshake writes are not packet records; examine only writes after
   // the greeting and access-confirmation byte.
   var sends [][]byte
   for len(host.writes)>0{sends=append(sends,<-host.writes)}
   if len(sends)<5{t.Fatal("missing wire writes")}
   visual:=sends[3:]
   if !post{
    if len(visual)<2||visual[0][0]!=10||len(visual[0])<26||visual[0][9]!=3||len(visual[1])!=9||visual[1][0]!=10{
     t.Fatal("cursor/layout/image not batched or idle cursor held",visual)
    }
   }else{
    if len(visual)<5||len(visual[0])!=9||visual[0][0]!=10||visual[1][0]!=3||visual[2][0]!=5||visual[3][0]!=0||len(visual[4])!=9||visual[4][0]!=10{
     t.Fatal("post ordering changed",visual)
    }
   }
  })
 }
}
