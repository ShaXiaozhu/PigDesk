package mesh

import(
 "bytes"
 "encoding/binary"
 "image"
 "image/jpeg"
 "io"
 "net"
 "testing"
 "time"
)

func TestScrollMatchesPixels(t *testing.T){
 const w,h=641,481
 prev:=make([]byte,w*h*4)
 for i:=0;i<w*h;i++{
  prev[4*i]=byte(i%w)
  prev[4*i+1]=byte(i/w)
  prev[4*i+2]=byte(i/w>>8)
  prev[4*i+3]=255
 }
 for _,dy:=range []int{-41,37}{
  now:=bytes.Clone(prev)
  for y:=max(-dy,0);y<min(h,h-dy);y++{
   copy(now[y*w*4:(y+1)*w*4],prev[(y+dy)*w*4:])
  }
  // One changed pixel in the scrolled area must be sent, not copied.
  now[(240*w+221)*4]^=1
  var a tileAtlas
  var buf bytes.Buffer
  if !a.scroll(&buf,now,prev,w,h,86,image.Rect(0,0,w,h),w*h){t.Fatal("no scroll")}
  b:=buf.Bytes()
  if string(b[:2])!="PS"||int(int16(binary.BigEndian.Uint16(b[2:])))!=dy{t.Fatal("bad delta")}
  n:=int(binary.BigEndian.Uint16(b[4:]))
  b=b[6:]
  const cols=(w+31)/32
  seen:=map[int]bool{}
  for i:=0;i<n;i++{
   pos,length:=int(binary.BigEndian.Uint16(b)),int(binary.BigEndian.Uint16(b[2:]))
   b=b[4:]
   if pos%cols+length>cols{t.Fatal("crossed row")}
   for id:=pos;id<pos+length;id++{
    if seen[id]{t.Fatal("duplicate copy")}
    seen[id]=true
    x,y:=id%cols*32,id/cols*32
    for j:=y;j<min(y+32,h);j++{
     a,z:=(j*w+x)*4,(j*w+min(w,x+32))*4
     if !bytes.Equal(now[a:z],prev[a+dy*w*4:z+dy*w*4]){t.Fatal("false match")}
    }
   }
  }
  residual:=int(binary.BigEndian.Uint16(b))
  b=b[2:]
  for i:=0;i<residual;i++{
   id:=int(binary.BigEndian.Uint16(b));b=b[2:]
   if seen[id]{t.Fatal("overlap")}
   seen[id]=true
  }
  if _,err:=jpeg.Decode(bytes.NewReader(b));err!=nil{t.Fatal(err)}
  for i:=0;i<w*h;i++{
   if !seen[(i/w/32)*cols+i%w/32]&&!bytes.Equal(now[i*4:i*4+4],prev[i*4:i*4+4]){t.Fatal("missed change")}
  }
  t.Logf("dy=%d copied=%d residual=%d bytes=%d",dy,len(seen)-residual,residual,buf.Len())
 }
}

func TestVerifiedReversePeer(t *testing.T){
 a,b:=net.Pipe();defer a.Close();defer b.Close()
 n:=&Node{active:true,configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc",IP:"100.64.0.2"}}},sessions:map[net.Conn]string{a:"pc"}}
 if n.activeAddress(a,"pc").String()!="100.64.0.2"||n.activeAddress(b,"pc").IsValid(){t.Fatal("session mismatch")}
 n.info.Peers[0].IP="192.168.1.1"
 if n.activeAddress(a,"pc").IsValid(){t.Fatal("non-mesh IP")}
}

func TestRelayPreviewCap(t *testing.T){
 g:=linkGuard{enabled:true,level:4}
 var w frameWindow
 w.push(0,190062,true,time.Now())
 if !g.drain(&w)||!g.preview(&w){t.Fatal("lost small update opportunity")}
 w.push(11,1024,true,time.Now())
 if g.preview(&w){t.Fatal("duplicate preview")}
 w.pop(time.Now())
 w.pace.expand=true
 for w.count<6{
  if !g.preview(&w)&&w.blocked(){t.Fatal("premature stall")}
  w.push(11,1024,true,time.Now())
 }
 if g.preview(&w)||!w.blocked(){t.Fatal("credit overflow")}
}

// Do not ACK the large frame. A small patch must still reach the receiver
// before the deadline, with the same requested dimensions and JPEG quality.
func TestRelayStreamDoesNotWaitForLargeAck(t *testing.T){
 a,b:=net.Pipe();defer b.Close()
 b.SetDeadline(time.Now().Add(3*time.Second))
 n:=&Node{configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{a:"pc"}}
 var large bool
 status:=make(chan bool,1)
 go n.stream(a,a,"pc",nil,func(p video)[]byte{
  if !p.scroll{return []byte{99}}
  if !large{large=true;return make([]byte,190062)}
  expected,_:=(options{fast:true}).resolve([]display{p.display},profiles[1])
  select{case status<-p.deferred!=nil&&p.width==expected.width&&p.height==expected.height&&p.quality==expected.quality:default:}
  return []byte{'P','D',0,0,0,0,1,2,3}
 },func(byte,uint16,uint16){})
 read:=func(size int)[]byte{
  buf:=make([]byte,size);if _,e:=io.ReadFull(b,buf);e!=nil{t.Fatal(e)};return buf
 }
 g:=read(49);b.Write(g[17:])
 if read(1)[0]!=1{t.Fatal("auth")}
 b.Write([]byte{12,0,0,220,7})
 pending:=false
 for i:=0;i<12;i++{
  head:=read(4)
  data:=read(int(binary.BigEndian.Uint32(head)&0xffffff))
  switch head[0]{
   case 0:
    if len(data)==190062{pending=true}else{b.Write(make([]byte,5))}
   case 8:
    if !pending||!(<-status){t.Fatal("wrong credit or image settings")}
    return
  }
 }
 t.Fatal("no preview")
}
