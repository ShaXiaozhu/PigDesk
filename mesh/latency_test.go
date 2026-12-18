package mesh

import (
 "image"
 "testing"
 "time"
)

func TestDamageBounds(t *testing.T){
 const w,h=1919,1079
 a:=make([]byte,w*h*4)
 b:=make([]byte,len(a))
 if !damage(a,b,w,h).Empty(){t.Fatal("idle desktop")}
 set:=func(x,y int){a[(y*w+x)*4+2]=255}
 set(233,357)
 if got:=damage(a,b,w,h);got!=image.Rect(224,352,240,368){t.Fatal(got)}
 set(1918,1078)
 if got:=damage(a,b,w,h);got!=image.Rect(224,352,w,h){t.Fatal(got)}
 set(0,0)
 if got:=damage(a,b,w,h);got!=image.Rect(0,0,w,h){t.Fatal(got)}
}
func TestPressureRecovery(t *testing.T){
 var q pressure
 const period=16*time.Millisecond
 q.observe(time.Second,period)
 if q.quality(68)!=68{t.Fatal("one jitter spike")}
 for i:=0;i<18;i++{q.observe(time.Second,period)}
 if q.quality(46)!=32||q.quality(68)>=68{t.Fatal(q)}
 for i:=0;i<96;i++{q.observe(0,period)}
 if q.quality(68)!=68{t.Fatal("no recovery")}
}

func TestOrderedPatchCredits(t *testing.T){
 var w frameWindow
 for round:=0;round<100;round++{
  for i:=0;i<4;i++{
   if w.blocked(){t.Fatal("early stall",round,i)}
   w.push(8,8192,true)
  }
  if !w.blocked(){t.Fatal("unbounded patches")}
  if w.pop()||w.blocked(){t.Fatal("patch credit")}
  w.push(0,50000,true)
  for i:=0;i<3;i++{
   if !w.blocked()||w.pop(){t.Fatal("full frame must drain in order")}
  }
  if w.blocked()||!w.pop(){t.Fatal("lost pressure sample")}
  for _,kind:=range []byte{0,4,7,8}{
   w.push(kind,8193,false)
   w.push(8,400,true)
   if !w.blocked(){t.Fatal("extended ineligible window",kind)}
   w.pop();w.pop()
  }
 }
}
