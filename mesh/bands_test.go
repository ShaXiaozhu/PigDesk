package mesh

import(
 "bytes"
 "compress/zlib"
 "encoding/binary"
 "image"
 "image/jpeg"
 "io"
 "net"
 "testing"
 "time"
)

func TestRelayBands(t *testing.T){
 for _,dim:=range [][3]int{{1280,720,68},{1920,1080,86},{1281,769,68}}{
  w,h,q:=dim[0],dim[1],dim[2]
  src:=image.NewRGBA(image.Rect(0,0,w,h))
  for y:=0;y<h;y++{
   for x:=0;x<w;x++{
    i:=(y*w+x)*4
    shade:=byte(251)
    if y%51<18&&x>w/6&&x<w*4/5&&x%21<15&&(x*7+y*11)%17<9{shade=40}
    src.Pix[i],src.Pix[i+1],src.Pix[i+2],src.Pix[i+3]=shade,shade,shade,255
   }
  }
  var reference bytes.Buffer
  if err:=jpeg.Encode(&reference,src,&jpeg.Options{Quality:q});err!=nil{t.Fatal(err)}
  full,err:=jpeg.Decode(bytes.NewReader(reference.Bytes()))
  if err!=nil{t.Fatal(err)}
  var transport relayWriter
  var sink wireSink
  p:=video{profile:profile{quality:q},width:w,height:h,bands:&bandFrame{pixels:src.Pix}}
  total,err:=transport.bands(&sink,&videoWriter{},p)
  if err!=nil||total!=sink.payload.Len(){t.Fatal("transport size",err)}
  first,rows,n:=0,0,0
  for sink.payload.Len()>0{
   header:=binary.BigEndian.Uint32(sink.payload.Next(4))
   kind:=byte(header>>24)
   data:=sink.payload.Next(int(header&0xffffff))
   if first==0{first=len(data)+4}
   if kind==13{
    kind=data[0]
    expected:=int(binary.BigEndian.Uint32(data)&0xffffff)
    r,e:=zlib.NewReader(bytes.NewReader(data[4:]));if e!=nil{t.Fatal(e)}
    data,e=io.ReadAll(r);r.Close()
    if e!=nil||len(data)!=expected{t.Fatal("inflate",e)}
   }
   if kind!=12||int(binary.BigEndian.Uint16(data))!=rows{t.Fatal("sequence")}
   piece,e:=jpeg.Decode(bytes.NewReader(data[2:]));if e!=nil{t.Fatal(e)}
   if piece.Bounds().Dx()!=w||piece.Bounds().Dy()<2{t.Fatal(piece.Bounds())}
   for y:=0;y<piece.Bounds().Dy();y++{
    for x:=0;x<w;x++{
     if full.At(x,y+rows)!=piece.At(x,y){t.Fatal("pixel mismatch",x,y+rows)}
    }
   }
   rows+=piece.Bounds().Dy();n++
  }
  t.Logf("%dx%d quality=%d single=%d first=%d total=%d bands=%d",w,h,q,reference.Len(),first,total,n)
  if n>8||n<2||rows!=h||first*2>=reference.Len(){t.Fatal("no early display")}
 }
}

func TestEarlyProfile(t *testing.T){
 a,b:=net.Pipe();defer b.Close()
 b.SetDeadline(time.Now().Add(3*time.Second))
 n:=&Node{configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{a:"pc"}}
 got:=make(chan video,1)
 go n.stream(a,a,"pc",nil,func(p video)[]byte{got<-p;return nil},func(byte,uint16,uint16){})
 greeting:=make([]byte,49)
 if _,err:=io.ReadFull(b,greeting);err!=nil{t.Fatal(err)}
 go b.Write(append(greeting[17:],11,0,0,0,0,12,0,0,220,1,12,0,0,220,9,10,2,0,0,1))
 if _,err:=io.ReadFull(b,greeting[:1]);err!=nil||greeting[0]!=1{t.Fatal("handshake",err)}
 // The stream emits the negotiated status before calling capture.
 // net.Pipe has no buffer, so consume that response like the client.
 var status [8]byte
 if _,err:=io.ReadFull(b,status[:]);err!=nil||status[0]!=2||status[3]!=4||status[4]!=2||status[7]!=1{
  t.Fatal("first profile report",status,err)
 }
 select{
 case p:=<-got:
  if p.quality!=86||!p.patch||!p.adaptive{t.Fatal("temporary default",p)}
 case <-time.After(2*time.Second):t.Fatal("no initial capture")
 }
}
