package mesh

import "bytes"

// Both ends store the same complete, independently decodable payloads.
// The ordered stream carries explicit slot writes, including on cancelled
// frames. No reliance on hashes, ACK timing or frame sequence numbers.
type stripStore struct{
 slots [24][]byte
 next int
}
func(s *stripStore)wrap(kind byte,data []byte)(byte,[]byte){
 if kind!=12&&kind!=13&&kind!=20||len(data)<128||len(data)>131072{return kind,data}
 for _,b:=range s.slots{
  if len(b)==len(data)+2&&b[1]==kind&&bytes.Equal(b[2:],data){
   return 21,b[:1]
  }
 }
 i:=s.next
 s.next=(i+1)%len(s.slots)
 // The ordered writer finishes sending before the next wrap. Keep the
 // slot's wire prefix in its own buffer and avoid copying the payload again.
 b:=append(s.slots[i][:0],byte(i),kind)
 s.slots[i]=append(b,data...)
 return 21,s.slots[i]
}

// One small ring per encoding lane. Reuse only complete independent
// strips after comparing every source byte. Never reuse patches, dirty
// references, other quality settings, or route measurement frames.
type rawBand struct{
 y,width,quality int
 pixels,packet []byte
 kind byte
}
type bandHistory struct{
 recent [8]rawBand
 next int
}
func(h *bandHistory)lookup(src []byte,y,w,q int)(byte,[]byte){
 for i:=range h.recent{
  s:=&h.recent[i]
  if s.y==y&&s.width==w&&s.quality==q&&bytes.Equal(src,s.pixels){return s.kind,s.packet}
 }
 return 0,nil
}
func(h *bandHistory)remember(src []byte,y,w,q int,b encodedBand){
 if b.err!=nil||b.kind!=12&&b.kind!=13&&b.kind!=20||len(b.data)<128||len(b.data)>131072||len(src)>1536*1024{return}
 s:=&h.recent[h.next]
 h.next=(h.next+1)%len(h.recent)
 s.y,s.width,s.quality,s.kind=y,w,q,b.kind
 if len(src)>cap(s.pixels){s.pixels=make([]byte,len(src))}
 s.pixels=append(s.pixels[:0],src...)
 s.packet=append(s.packet[:0],b.data...)
}
