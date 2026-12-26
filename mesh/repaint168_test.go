package mesh

import (
 "testing"
 "time"
)

func TestRelayRepaint168(t *testing.T){
 anchor:=time.Unix(123,0)
 for _,fps:=range []int{18,30,60}{
  period:=time.Second/time.Duration(fps)
  old:=anchor.Add(time.Second/60)
  early,later:=repaintCheck(anchor,period,5*time.Millisecond,true,time.Time{})
  if early.Sub(anchor)!=time.Second/120||later!=old{t.Fatal("first retry",fps,early,later)}
  next,again:=repaintCheck(early,period,5*time.Millisecond,false,later)
  if next!=old||!again.IsZero(){t.Fatal("missed original check",fps)}
  for _,c:=range []struct{burst bool; cost time.Duration}{{false,0},{true,7*time.Millisecond}}{
   next,pending:=repaintCheck(anchor,period,c.cost,c.burst,time.Time{})
   if next!=old||!pending.IsZero(){t.Fatal("extra work",fps,c)}
  }
  t.Logf("repaint168 %d fps quiet input empty capture: scheduled retry %v vs %v, second deadline unchanged",fps,early.Sub(anchor),old.Sub(anchor))
 }
}
