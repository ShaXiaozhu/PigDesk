package mesh

import (
 "bytes"
 "image"
 "image/color"
 "image/png"
 "net"
 "os"
 "sync/atomic"
 "testing"
 "time"
)

// Serve only synthetic patches over adb reverse on an isolated runner.
// No desktop capture or OS input injection.
func TestAndroidInteraction(t *testing.T){
 if os.Getenv("PIGDESK_ADB_TEST")!="1"{t.Skip()}
 l,err:=net.ListenTCP("tcp4",&net.TCPAddr{IP:net.IPv4(127,0,0,1),Port:38746})
 if err!=nil{t.Fatal(err)}
 defer l.Close()
 patch:=func(red byte)[]byte{
  img:=image.NewRGBA(image.Rect(0,0,32,32))
  img.SetRGBA(0,0,color.RGBA{red,0,0,255})
  var b bytes.Buffer
  b.Write([]byte{'P','D',0,0,0,0})
  if e:=png.Encode(&b,img);e!=nil{t.Fatal(e)}
  return b.Bytes()
 }
 before,after:=patch(1),patch(2)
 if err:=os.WriteFile("../samples/ready",nil,0600);err!=nil{t.Fatal(err)}
 for i:=0;i<20;i++{
  l.SetDeadline(time.Now().Add(15*time.Second))
  c,e:=l.Accept()
  if e!=nil{t.Fatal(e)}
  n:=&Node{configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{c:"pc"}}
  var clicked atomic.Bool
  seq:=0
  n.stream(c,c,"pc",nil,func(p video)[]byte{
   seq++
   if seq==1{return before[6:]}
   if seq<=5{return before}
   if clicked.Swap(false){return after}
   return []byte{}
  },func(op byte,x,y uint16){if op==3{clicked.Store(true)}})
 }
 serveEditor(t,l)
 liveFrameProbe(t,l,"Tokyo")
 liveFrameProbe(t,l,"NYC")
 for _,region:=range []string{"HKG1","HKG2","HKG3"}{liveFrameProbe(t,l,region)}
 if os.Getenv("PIGDESK_LIVE_LAB")=="1"{regionalLab(t)}
}
