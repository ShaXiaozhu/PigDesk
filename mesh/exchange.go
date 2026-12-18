package mesh
import("encoding/json";"unicode/utf8")

// Only user-selected content is transferred. No paths, remote reads or execution.
const maxPost=6<<20
type note struct{ Text string; Name string; Data []byte }
func validNote(raw []byte)bool{
 if len(raw)==0||len(raw)>maxPost||!utf8.Valid(raw){return false}
 var m note
 if json.Unmarshal(raw,&m)!=nil{return false}
 if m.Name==""{return m.Data==nil && len(m.Text)>0&&len(m.Text)<=8192}
 return m.Text==""&&len(m.Name)<=512&&len(m.Data)>0&&len(m.Data)<=4<<20
}
func(n *Node)Exchange(id int,raw string)string{
 n.mu.Lock();defer n.mu.Unlock()
 if !n.active || n.info.Channel==0||n.info.Channel!=id{return ""}
 if raw==""{
  if len(n.inbox)==0{return ""}
  msg:=n.inbox[0];n.inbox=n.inbox[1:];n.info.Pending=len(n.inbox)
  return string(msg)
 }
 if len(n.outbox)>=8||!validNote([]byte(raw)){return ""}
 
 n.outbox=append(n.outbox,[]byte(raw));return "ok"
}
