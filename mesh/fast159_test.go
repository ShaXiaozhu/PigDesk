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
 for _,level:=range []int{3,4,5,6}{
  r:=relayWriter{spare:&relayWriter{}}
  for _,lane:=range []*relayWriter{&r,r.spare}{
   lane.ink.z,_=zlib.NewWriterLevel(&lane.ink.out,level)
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
