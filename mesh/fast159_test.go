package mesh

import(
 "testing"
 "time"
 "compress/zlib"
 "sort"
)

func TestRelayFrame159(t *testing.T){
 p:=editorVideo()
 p.bands.force,p.bands.ink,p.bands.lead=true,true,true
 for _,level:=range []int{3,6,0}{
  r:=relayWriter{spare:&relayWriter{}}
  for _,lane:=range []*relayWriter{&r,r.spare}{
   if level==0{continue}
   lane.ink.z,_=zlib.NewWriterLevel(&lane.ink.out,level)
   lane.ink.tail=lane.ink.z
  }
  var full,first []int
  size:=0
  for i:=0;i<9;i++{
   s:=&leadSink{start:time.Now()}
   n,e:=r.bands(s,&videoWriter{},p)
   elapsed:=time.Since(s.start)
   if e!=nil||n==0{t.Fatal(e)}
   size=n
   if i==0{continue}
   first=append(first,int(s.first.Microseconds()))
   full=append(full,int(elapsed.Microseconds()))
  }
  sort.Ints(first);sort.Ints(full)
  t.Logf("frame159 level=%d bytes=%d firstUs=%d fullUs=%d",level,size,first[4],full[4])
 }
}

func TestRelayBoundedClick159(t *testing.T){
 var w frameWindow
 g:=linkGuard{enabled:true,relay:true,level:2}
 if inputSlot(g,&w,time.Second)!=8*time.Millisecond{t.Fatal("late click")}
 if inputSlot(g,&w,100*time.Millisecond)!=time.Second/60{t.Fatal("unpaced burst")}
 w.push(11,1000,true,time.Now())
 if inputSlot(g,&w,time.Second)!=time.Second/60{t.Fatal("queue bypass")}
}

func TestRelayExactHistory159(t *testing.T){
 var h bandHistory
 src:=make([]byte,4096)
 data:=make([]byte,256)
 h.remember(src,96,128,86,encodedBand{kind:20,data:data})
 data[0]=4
 if k,d:=h.lookup(src,96,128,86);k!=20||d[0]!=0{t.Fatal("packet ownership")}
 for _,args:=range [][3]int{{0,128,86},{96,64,86},{96,128,68}}{
  if _,d:=h.lookup(src,args[0],args[1],args[2]);d!=nil{t.Fatal("wrong geometry or quality")}
 }
 src[len(src)-1]=1
 if _,d:=h.lookup(src,96,128,86);d!=nil{t.Fatal("stale pixel")}
 h.remember(src,96,128,86,encodedBand{kind:18,data:data})
 if _,d:=h.lookup(src,96,128,86);d!=nil{t.Fatal("dependent strip")}
}
