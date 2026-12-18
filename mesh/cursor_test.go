package mesh

import(
 "io"
 "net"
 "testing"
 "time"
)

func TestArrowNegotiation(t *testing.T){
 a,b:=net.Pipe()
 defer b.Close()
 b.SetDeadline(time.Now().Add(4*time.Second))
 n:=&Node{configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{a:"pc"}}
 var seq byte
 go n.stream(a,a,"pc",nil,func(p video)[]byte{
  if p.cursor==nil{return []byte{99}}
  seq++
  *p.cursor=[5]byte{1,0,seq,0,1}
  return []byte{}
 },func(byte,uint16,uint16){})
 read:=func(size int)[]byte{
  buf:=make([]byte,size);if _,e:=io.ReadFull(b,buf);e!=nil{t.Fatal(e)};return buf
 }
 g:=read(49);b.Write(g[17:])
 if read(1)[0]!=1{t.Fatal("auth")}
 b.Write([]byte{12,0,0,156,1})
 armed:=false
 arrows:=0
 for i:=0;i<14;i++{
  head:=read(4);data:=read(int(head[3]))
  switch head[0]{
   case 0,7:b.Write(make([]byte,5))
   case 3:
    if data[7]&4!=0&&!armed{
     armed=true
     b.Write([]byte{12,0,0,156,3})
    }
   case 10:
    arrows++
    if !armed||len(data)!=5||data[0]!=1||int(data[2])!=arrows{t.Fatal("bad pointer update")}
    if arrows==4{return}
  }
 }
 t.Fatal("standalone pointer updates stalled")
}
