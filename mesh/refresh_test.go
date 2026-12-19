package mesh

import (
 "encoding/binary"
 "io"
 "net"
 "testing"
 "time"
)

func TestRelayRequestedFrame(t *testing.T){
 for _,quick:=range []bool{false,true}{testRequestedFrame(t,quick)}
}
func testRequestedFrame(t *testing.T,quick bool){
 a,b:=net.Pipe()
 defer b.Close()
 b.SetDeadline(time.Now().Add(6*time.Second))
 n:=&Node{configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{a:"pc"}}
 first:=true
 go n.stream(a,a,"pc",nil,func(p video)[]byte{
  if first{first=false;return []byte{99}}
  if p.bands!=nil&&p.bands.force{
   if p.bands.reuse{return nil}
   p.bands.pixels=desktopFixture(p.width,p.height).Pix
   return []byte{'P','B'}
  }
  return []byte{}
 },func(byte,uint16,uint16){})
 read:=func(size int)[]byte{
  data:=make([]byte,size)
  if _,err:=io.ReadFull(b,data);err!=nil{t.Fatal(err)}
  return data
 }
 greeting:=read(49)
 if _,err:=b.Write(greeting[17:]);err!=nil{t.Fatal(err)}
 if read(1)[0]!=1{t.Fatal("handshake")}
 if _,err:=b.Write([]byte{12,0,0,252,63,10,1,0,0,1});err!=nil{t.Fatal(err)}
 tagged:=false
 for i:=0;i<18;i++{
  header:=binary.BigEndian.Uint32(read(4))
  data:=read(int(header&0xffffff))
  switch header>>24{
  case 0:
   req:=[]byte{0,0,0,0,0}
   if quick{req=append(req,12,254,7,0,25)}
   req=append(req,12,255,47,0,25)
   if _,err:=b.Write(req);err!=nil{t.Fatal(err)}
  case 16:
   if !quick&&len(data)!=1||quick&&(len(data)!=2||data[1]!=1)||data[0]!=47{t.Fatal("wrong request ID")}
   tagged=true
  case 12,13:
   if !tagged{t.Fatal("untagged frame")}
   return
  case 15:t.Fatal("used old pixels")
  }
 }
 t.Fatal("no response")
}
