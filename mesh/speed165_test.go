package mesh

import (
 "bytes"
 "image"
 "testing"
 "time"
)

func TestRelayStableLead165(t *testing.T) {
 p:=editorVideo()
 f:=p.bands
 f.ink,f.reuse,f.revisit=true,true,true
 f.prior=bytes.Clone(f.pixels)
 img:=&image.RGBA{Pix:f.pixels,Stride:p.width*4,Rect:image.Rect(0,0,p.width,p.height)}
 var r relayWriter
 for _,y:=range []int{0,144,1008}{
  got:=r.encodeBand(img,p,y,144)
  old:=r.standardBand(img,p,y,144)
  if got.kind!=15||old.kind!=got.kind||got.end!=old.end||!bytes.Equal(got.data,old.data){t.Fatal("reference",y)}
 }
 f.prior[144*img.Stride-4]^=1
 if r.encodeBand(img,p,0,144).kind==15{t.Fatal("missed last pixel")}
 f.prior[144*img.Stride-4]^=1
 f.dirty=1
 if r.encodeBand(img,p,0,144).kind==15{t.Fatal("dirty reference")}
 f.dirty=0
 f.force=true
 if r.encodeBand(img,p,0,144).kind==15{t.Fatal("forced refresh")}
}

func TestRelayLateProgress165(t *testing.T) {
 now:=time.Unix(1000,0)
 var w frameWindow
 w.push(0,240*1024,true,now)
 w.slots[w.head].banded=true
 g:=linkGuard{enabled:true,relay:true,level:3}
 if g.advance(&w,deliveryNotice{now.Add(665*time.Millisecond),20,48}){t.Fatal("long tail")}
 if g.advance(&w,deliveryNotice{now.Add(695*time.Millisecond),0,66}){t.Fatal("untimed")}
 late:=deliveryNotice{now.Add(744*time.Millisecond),36,96}
 if !g.advance(&w,late)||g.advance(&w,late)||w.count!=1{t.Fatal("expected one bounded successor without retiring ACK")}
 w.pop(now.Add(820*time.Millisecond))
 if w.count!=0{t.Fatal("final ACK")}
 t.Log("synthetic 240 KiB relay frame: eligible at 744 ms instead of waiting for 820 ms final ACK")
}

func TestRelayDetourOrder165(t *testing.T) {
 for _, tc := range []struct{
  home,peer string
  baseline int
  want string
 }{
  {"sea","tor",675,"tpe"},
  {"sea","tor",250,"sea"},
  {"sea","tok",700,"sea"},
  {"hkg","tor",800,"hkg"},
  {"sea","",650,"sea"},
 } {
  rows:=[]RelayLine{{Code:tc.home,ID:1},{Code:"hkg",ID:2,MS:105},{Code:"tpe",ID:3,MS:70},{Code:"sha",ID:4,MS:-1},{Code:"hk",ID:1000,MS:10}}
  prioritizeDetourTrial(rows,tc.home,tc.peer,tc.baseline)
  if rows[0].Code!=tc.want || rows[0].FrameMS!=0 {t.Fatal(tc,rows)}
  if tc.want=="tpe" && (rows[1].Code!="sea" || rows[2].Code!="hkg"){t.Fatal("lost fallback",rows)}
 }
}
