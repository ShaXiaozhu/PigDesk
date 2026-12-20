package mesh

import(
 "bytes"
 "io"
 "testing"
)

// Compare the exact byte stream (including headers), not just the video
// payload. A frame-local correlation/probe tag must still arrive before
// its image even on older parsers that read one record at a time.
func TestRelayFramePrefix163(t *testing.T){
 type rec struct{kind byte;data []byte}
 variants:=[][]rec{
  nil,
  {{14,[]byte{0x12,0x34}}},
  {{16,[]byte{7}}},
  {{16,[]byte{7,1}}},
  {{14,[]byte{0x12,0x34}},{16,[]byte{7,1}}},
 }
 var r relayWriter
 var wire videoWriter
 for _,markers:=range variants{
  for _,size:=range []int{1,128,8192,8193,32768,32769,65537}{
   var separate,combined wireSink
   for _,marker:=range markers{
    if err:=packet(&separate,marker.kind,marker.data);err!=nil{t.Fatal(err)}
    if !wire.stage(marker.kind,marker.data){t.Fatal("valid prefix rejected",marker)}
   }
   if combined.calls!=0{t.Fatal("metadata emitted separately")}
   data:=bytes.Repeat([]byte{byte(size)},size)
   if err:=r.sendBand(&separate,&videoWriter{},12,data);err!=nil{t.Fatal(err)}
   if err:=r.sendBand(&combined,&wire,12,data);err!=nil{t.Fatal(err)}
   want:=1
   if size>32768{want=2}
   if wire.pending!=0||combined.calls!=want||separate.calls!=want+len(markers)||
      !bytes.Equal(separate.payload.Bytes(),combined.payload.Bytes()){
    t.Fatal("prefix framing or write count changed",size,len(markers),separate.calls,combined.calls)
   }
  }
 }
 t.Log("same ordered wire bytes: one frame-local marker + ordinary band 2 writes -> 1; two markers 3 -> 1; large bands retain the 8 KiB lead")
 // Invalid, unrelated, duplicate or reordered markers must not alter
 // the pending valid record or leak into a future frame.
 if wire.stage(5,[]byte{1})||wire.stage(14,[]byte{1})||wire.stage(16,nil){t.Fatal("bad prefix accepted")}
 if !wire.stage(16,[]byte{7})||wire.stage(14,[]byte{0,1})||wire.stage(16,[]byte{8}){t.Fatal("invalid prefix order")}
 var expected,actual wireSink
 if err:=packet(&expected,16,[]byte{7});err!=nil{t.Fatal(err)}
 if err:=packet(&expected,0,[]byte{99});err!=nil{t.Fatal(err)}
 if err:=wire.send(&actual,0,[]byte{99});err!=nil{t.Fatal(err)}
 if actual.calls!=1||!bytes.Equal(expected.payload.Bytes(),actual.payload.Bytes()){t.Fatal("prefix mutated")}
 // Keep the existing small lead write for non-band video larger than
 // 8 KiB. Do not extend the medium-band batching policy to other codecs.
 expected,actual=wireSink{},wireSink{}
 nonBand:=bytes.Repeat([]byte{42},8193)
 if err:=packet(&expected,14,[]byte{0,1});err!=nil{t.Fatal(err)}
 if err:=(&videoWriter{}).send(&expected,0,nonBand);err!=nil{t.Fatal(err)}
 if !wire.stage(14,[]byte{0,1}){t.Fatal("prefix")}
 if err:=wire.send(&actual,0,nonBand);err!=nil{t.Fatal(err)}
 if expected.calls!=3||actual.calls!=2||!bytes.Equal(expected.payload.Bytes(),actual.payload.Bytes()){
  t.Fatal("non-band lead changed")
 }
}

// Abort before any video: the reader must see the same tag/discard
// sequence and the rollback must finish before the writer is reused.
func TestRelayPrefixAbort163(t *testing.T){
 var r relayWriter
 var w videoWriter
 var separate,combined wireSink
 tag,probe:=[]byte{0,42},[]byte{7,1}
 if !w.stage(14,tag)||!w.stage(16,probe){t.Fatal("prefix")}
 if err:=packet(&separate,14,tag);err!=nil{t.Fatal(err)}
 if err:=packet(&separate,16,probe);err!=nil{t.Fatal(err)}
 if err:=packet(&separate,19,[]byte{1});err!=nil{t.Fatal(err)}
 restored:=false
 p:=video{profile:profile{quality:68},width:64,height:256,bands:&bandFrame{
  pixels:bytes.Repeat([]byte{224,224,224,255},64*256),force:true,
  stale:func()bool{return true},rollback:func(){restored=true},
 }}
 if size,err:=r.bands(&combined,&w,p);err!=nil||size!=0||!p.bands.aborted||!restored{
  t.Fatal("cancelled frame gained video credit or lost rollback",size,err)
 }
 if w.pending!=0||combined.calls!=1||!bytes.Equal(separate.payload.Bytes(),combined.payload.Bytes()){
  t.Fatal("discard prefix ordering")
 }
 // A replacement can use the same input correlation ID; no previous
 // probe or discard may appear in its bytes.
 separate,combined=wireSink{},wireSink{}
 if !w.stage(14,tag){t.Fatal("stale prefix")}
 if err:=packet(&separate,14,tag);err!=nil{t.Fatal(err)}
 if err:=packet(&separate,0,[]byte{2});err!=nil{t.Fatal(err)}
 if err:=w.send(&combined,0,[]byte{2});err!=nil{t.Fatal(err)}
 if combined.calls!=1||!bytes.Equal(separate.payload.Bytes(),combined.payload.Bytes()){t.Fatal("replacement prefix")}
}

// A defective writer returning fewer bytes without an error cannot
// silently report a complete frame and advance the ACK window.
type prefixShortWriter struct{wireSink;shortAt int}
func(s *prefixShortWriter)Write(data []byte)(int,error){
 if s.calls+1==s.shortAt{
  return s.wireSink.Write(data[:len(data)-1])
 }
 return s.wireSink.Write(data)
}
func TestRelayPrefixShortWrite163(t *testing.T){
 for _,shortAt:=range []int{1,2}{
  var w videoWriter
  s:=prefixShortWriter{shortAt:shortAt}
  if !w.stage(14,[]byte{0,1}){t.Fatal("prefix")}
  if err:=w.send(&s,12,make([]byte,65537));err!=io.ErrShortWrite||w.pending!=0{
   t.Fatal("short write accepted",shortAt,err)
  }
 }
}
