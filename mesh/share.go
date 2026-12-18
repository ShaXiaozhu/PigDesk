package mesh

import (
 "crypto/hmac"
 "crypto/sha256"
 "crypto/rand"
 "encoding/binary"
 "io"
 "net"
 "time"
)

func(n *Node) Password(b []byte) bool {
 if len(b)!=48 && len(b)!=0{return false}
 n.mu.Lock();defer n.mu.Unlock()
 n.configured=true
 n.pass=append([]byte(nil),b...)
 for c:=range n.sessions{c.Close();delete(n.sessions,c)}
 return true
}

func proof(key,nonce []byte)[]byte{
 h:=hmac.New(sha256.New,key)
 h.Write(nonce)
 return h.Sum(nil)
}

// Only reachable after same-owner verification on the userspace network.
// Send a fresh challenge per connection. No input or pixels before verification.
func(n *Node)share(c,peer net.Conn,id string,pass []byte){
 n.stream(c,peer,id,pass,capture,control)
}
func(n *Node)stream(c,peer net.Conn,id string,pass []byte,grab func()[]byte,input func(byte,uint16,uint16)){
 defer c.Close()
 c.SetDeadline(time.Now().Add(20*time.Second))
 // Ownership was established by WhoIs. The nonce echo only confirms readiness.
 var greeting [49]byte
 challenge:=greeting[1:]
 if len(pass)==48 {greeting[0]=1;copy(challenge[:16],pass[:16])} else if len(pass)!=0{return}
 if _,e:=rand.Read(challenge[16:]);e!=nil{return}
 if _,e:=c.Write(greeting[:]);e!=nil{return}
 var response [32]byte
 if _,e:=io.ReadFull(c,response[:]);e!=nil{return}
 expected:=challenge[16:]
 if greeting[0]==1 {expected=proof(pass[16:],challenge)}
 if !hmac.Equal(response[:],expected){
  c.Write([]byte{0});return
 }
 n.mu.Lock()
 if !n.configured || n.sessions[peer]!=id || !n.allowed(id) || n.active || !hmac.Equal(n.pass,pass){n.mu.Unlock();return}
 n.active=true
 n.mu.Unlock()
 defer func(){n.mu.Lock();n.active=false;n.mu.Unlock()}()
 if _,e:=c.Write([]byte{1});e!=nil{return}
 c.SetDeadline(time.Time{})
 ack:=make(chan struct{},2)
 done:=make(chan struct{})
 defer close(done)
 stopped:=make(chan struct{})
 go func(){
  defer c.Close()
  defer close(stopped)
  var held bool
  defer func(){if held{input(9,0,0)}}()
  var b [5]byte
  for {
   c.SetReadDeadline(time.Now().Add(25*time.Second))
   if _,err:=io.ReadFull(c,b[:]);err!=nil{return}
   if b[0]==0{select{case ack<-struct{}{}:case <-done:return};continue}
   n.mu.Lock()
   valid:=n.sessions[peer]==id && n.allowed(id)
   if valid{if b[0]==2{held=true}else if b[0]==3||b[0]==9{held=false};input(b[0],binary.BigEndian.Uint16(b[1:]),binary.BigEndian.Uint16(b[3:]))}
   n.mu.Unlock()
   if !valid{return}
  }
 }()
 tick:=time.NewTicker(time.Second/18);defer tick.Stop()
 var header [4]byte
 for frame:=0;;frame++{
  if frame>=2 {
   select{case <-ack:case <-stopped:return;case <-time.After(12*time.Second):return}
  }
  <-tick.C
  img:=grab()
  if len(img)==0||len(img)>4000000{return}
  binary.BigEndian.PutUint32(header[:],uint32(len(img)))
  c.SetWriteDeadline(time.Now().Add(12*time.Second))
  if _,e:=c.Write(header[:]);e!=nil{return}
  if _,e:=c.Write(img);e!=nil{return}
 }
}
