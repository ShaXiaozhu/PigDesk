package mesh

import "bytes"

// Both ends store the same complete, independently decodable payloads.
// The ordered stream carries explicit slot writes, including on cancelled
// frames. No reliance on hashes, ACK timing or frame sequence numbers.
type stripStore struct{
 slots [24][]byte
 next int
 scratch []byte
}
func(s *stripStore)wrap(kind byte,data []byte)(byte,[]byte){
 if kind!=12&&kind!=13&&kind!=20||len(data)<128||len(data)>131072{return kind,data}
 for i,b:=range s.slots{
  if len(b)==len(data)+1&&b[0]==kind&&bytes.Equal(b[1:],data){
   return 21,[]byte{byte(i)}
  }
 }
 i:=s.next
 s.next=(i+1)%len(s.slots)
 b:=append(s.slots[i][:0],kind)
 s.slots[i]=append(b,data...)
 s.scratch=append(s.scratch[:0],byte(i))
 s.scratch=append(s.scratch,s.slots[i]...)
 return 21,s.scratch
}
