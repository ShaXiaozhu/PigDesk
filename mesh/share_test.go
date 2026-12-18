package mesh
import("net";"testing";"time";"io";"bytes")
func TestRejectWrongPassword(t *testing.T){
 a,b:=net.Pipe();defer b.Close()
 b.SetDeadline(time.Now().Add(2*time.Second))
 n:=&Node{}
 go n.share(a,b,"pc",make([]byte,48))
 challenge:=make([]byte,49)
 if _,e:=io.ReadFull(b,challenge);e!=nil{t.Fatal(e)}
 if bytes.Equal(challenge[17:],make([]byte,32)){t.Fatal("missing nonce")}
 b.Write(make([]byte,32))
 var result [1]byte
 if _,e:=io.ReadFull(b,result[:]);e!=nil||result[0]!=0{t.Fatal("auth failure")}
 if _,e:=b.Read(result[:]);e!=io.EOF{t.Fatal("session not closed")}
}

func TestFullSession(t *testing.T){fullSession(t,true);fullSession(t,false)}
func fullSession(t *testing.T,password bool){
 a,b:=net.Pipe();defer b.Close()
 b.SetDeadline(time.Now().Add(4*time.Second))
 key:=bytes.Repeat([]byte{17},48)
 if !password{key=nil}
 n:=&Node{configured:true,pass:key,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{a:"pc"}}
 input:=make(chan uint16,1)
 done:=make(chan struct{})
 go func(){
  defer close(done)
  n.stream(a,a,"pc",key,func(video)[]byte{return []byte{99}},func(op byte,x,y uint16){if op==1{input<-x}})
 }()
 challenge:=make([]byte,49)
 if _,e:=io.ReadFull(b,challenge);e!=nil{t.Fatal(e)}
 if (challenge[0]==1)!=password {t.Fatal("wrong mode")}
 reply:=challenge[17:]
 if password{reply=proof(key[16:],challenge[1:])}
 if _,e:=b.Write(reply);e!=nil{t.Fatal(e)}
 payload:=make([]byte,11)
 if _,e:=io.ReadFull(b,payload);e!=nil||!bytes.Equal(payload,[]byte{1,0,0,0,1,99,0,0,0,1,99}){t.Fatal("frame",e)}
 if _,e:=b.Write([]byte{1,0,45,0,32});e!=nil{t.Fatal(e)}
 select{case x:=<-input:if x!=45{t.Fatal(x)};case <-time.After(time.Second):t.Fatal("input")}
 n.SetHost(false)
 select{case <-done:case <-time.After(time.Second):t.Fatal("session survived revocation")}
}

func TestAccountAccessRequiresVerifiedSession(t *testing.T){
 for _,reason:=range []string{"unconfigured","unknown","paused","removed","password","logout"}{
  t.Run(reason,func(t *testing.T){
   a,b:=net.Pipe();defer b.Close()
   b.SetDeadline(time.Now().Add(2*time.Second))
   n:=&Node{configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{a:"pc"}}
   switch reason{
   case "unconfigured": n.configured=false
   case "unknown": delete(n.sessions,a)
   case "paused": n.host=false
   case "removed": n.info.Peers[0].Removed=true
   case "password": n.pass=make([]byte,48)
   case "logout": n.info.Signout="pending"
   }
   go n.share(a,a,"pc",nil)
   var g [49]byte
   if _,e:=io.ReadFull(b,g[:]);e!=nil{t.Fatal(e)}
   if _,e:=b.Write(g[17:]);e!=nil{t.Fatal(e)}
   if _,e:=b.Read(g[:1]);e!=io.EOF{t.Fatal("accepted invalid session",e)}
  })
 }
}

func TestLocalTicket(t *testing.T){
 for _,valid:=range []bool{false,true}{
  a,b:=net.Pipe()
  var key [32]byte
  key[31]=1
  sent:=key
  if !valid{sent[31]=0}
  go b.Write(sent[:])
  if localAccess(a,key)!=valid{t.Fatal("ticket mismatch")}
  a.Close();b.Close()
 }
}

func TestMediaNegotiation(t *testing.T){
 a,b:=net.Pipe();defer b.Close()
 b.SetDeadline(time.Now().Add(4*time.Second))
 n:=&Node{configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{a:"pc"}}
 go n.stream(a,a,"pc",nil,func(p video)[]byte{return []byte{byte(p.quality),byte(p.fps)}},func(byte,uint16,uint16){})
 read:=func(size int)[]byte{
  buf:=make([]byte,size);if _,e:=io.ReadFull(b,buf);e!=nil{t.Fatal(e)};return buf
 }
 g:=read(49)
 b.Write(g[17:])
 if read(1)[0]!=1{t.Fatal("login")}
 if !bytes.Equal(read(6),[]byte{0,0,0,2,68,18}){t.Fatal("legacy default")}
 // Settings cannot enable capture without permission from the host.
 b.Write([]byte{10,2,1,1,9})
 b.Write([]byte{0,0,0,0,0})
 for i:=0;i<3;i++{
  head:=read(4)
  if head[0]==2{
   if !bytes.Equal(read(4),[]byte{2,2,1,9}){t.Fatal("permission or ping")}
   if !bytes.Equal(read(6),[]byte{0,0,0,2,86,24}){t.Fatal("profile not applied")}
   return
  }
  if head[0]!=0{t.Fatal("audio without permission")}
  read(2);b.Write([]byte{0,0,0,0,0})
 }
 t.Fatal("missing negotiation")
}

func TestMonitorMappingAndLimits(t *testing.T){
 list:=[]display{{0,0,1920,1080},{-2560,-100,2560,1440}}
 o:=options{index:1,width:1600,height:1200,fps:48,avc:true}
 v,b:=o.resolve(list,profiles[1])
 if v.width!=1600||v.height!=900||v.fps!=48||b[1]!=1||len(b)!=16||v.x!=-2560{t.Fatal(v,b)}
 if coord(0,v.x,v.w,-2560,4480)!=0||coord(65535,0,1920,-2560,4480)!=65535{t.Fatal("bad virtual bounds")}
 if coord(65535,v.x,v.w,-2560,4480)>=coord(0,0,1920,-2560,4480){t.Fatal("overlap")}
 o.width=65535;o.fps=200
 v,b=o.resolve(list[:1],profiles[1])
 if v.width!=1280||v.height!=720||v.fps!=18||b[1]!=0{t.Fatal("unsafe request or missing monitor",v)}
}

func TestExchangeIsolation(t *testing.T){
 n:=&Node{active:true}
 const note=`{"Text":"hello"}`
 if n.Exchange(0,note)!=""{t.Fatal("unnegotiated")}
 n.info.Channel=3
 if n.Exchange(2,note)!=""||n.Exchange(3,note)!="ok"{t.Fatal("channel")}
 if validNote([]byte(`{"Name":"wrong","Data":""}`))||validNote([]byte(`{"Text":""}`)){t.Fatal("empty")}
 n.active=false
 if n.Exchange(3,note)!=""{t.Fatal("ended")}
}

func TestChannelHandshake(t *testing.T){
 a,b:=net.Pipe();defer b.Close();b.SetDeadline(time.Now().Add(4*time.Second))
 n:=&Node{configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{a:"pc"}}
 go n.stream(a,a,"pc",nil,func(p video)[]byte{return []byte{1}},func(byte,uint16,uint16){})
 read:=func(size int)[]byte{v:=make([]byte,size);if _,err:=io.ReadFull(b,v);err!=nil{t.Fatal(err)};return v}
 b.Write(read(49)[17:])
 if read(1)[0]!=1{t.Fatal("login")}
 b.Write([]byte{11,5,0,2,208,12,0,25,0,1})
 posted:=false
 for i:=0;i<15;i++{
  h:=read(4);size:=int(h[1])*65536+int(h[2])*256+int(h[3])
  data:=read(size)
  switch h[0]{
  case 0:b.Write([]byte{0,0,0,0,0})
  case 3:
   if len(data)<12||data[7]&2==0||data[6]!=25{t.Fatal("layout",data)}
   msg:=[]byte(`{"Text":"test"}`)
   b.Write(append([]byte{15,0,0,0,byte(len(msg))},msg...))
   if n.Exchange(1,string(msg))!="ok"{t.Fatal("post")};posted=true
  case 5:
   if !posted||string(data)!=`{"Text":"test"}`||n.Exchange(1,"")!=string(data){t.Fatal("chat")}
   return
  }
 }
 t.Fatal("no chat received")
}

func TestFastProfilesAndRepeat(t *testing.T){
 list:=[]display{{0,0,1920,1080}}
 for i,want:=range []int{15,30,30,60}{
  v,_:=(options{fast:true}).resolve(list,profiles[i])
  if !v.fast||v.fps!=want{t.Fatal(v)}
 }
 v,_:=(options{fast:true,width:1280,height:720,fps:22}).resolve(list,profiles[3])
 if v.fps!=22{t.Fatal(v)}
 a,b:=net.Pipe();defer b.Close()
 b.SetDeadline(time.Now().Add(4*time.Second))
 n:=&Node{configured:true,host:true,info:Info{State:"Running",Peers:[]Peer{{ID:"pc"}}},sessions:map[net.Conn]string{a:"pc"}}
 first:=true
 go n.stream(a,a,"pc",nil,func(p video)[]byte{
  if p.fast&&!first{return []byte{}}
  first=false;return []byte{99}
 },func(byte,uint16,uint16){})
 read:=func(size int)[]byte{
  buf:=make([]byte,size);if _,e:=io.ReadFull(b,buf);e!=nil{t.Fatal(e)};return buf
 }
 g:=read(49);b.Write(g[17:])
 if read(1)[0]!=1{t.Fatal("auth")}
 b.Write([]byte{12,0,0,4,1})
 for i:=0;i<6;i++{
  head:=read(4);payload:=read(int(head[3]))
  if head[0]==7{
   if !bytes.Equal(payload,[]byte{0})||i==0{t.Fatal("bad repeat")}
   return
  }
  if head[0]==0{b.Write([]byte{0,0,0,0,0})}
 }
 t.Fatal("missing repeat")
}
