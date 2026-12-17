package mesh

import (
 "encoding/json"
 "os"
 "path/filepath"
 "strings"
 "unicode"
 "unicode/utf8"
)

// Keep local display choices separate from node identities and authentication.
type entry struct { Alias string; Removed bool }
type book map[string]entry

func loadBook(dir string)(book,error){
 data,err:=os.ReadFile(filepath.Join(dir,"address-book.json"))
 if os.IsNotExist(err){return book{},nil}
 if err!=nil{return nil,err}
 b:=book{}
 if err=json.Unmarshal(data,&b);err!=nil{return nil,err}
 if b==nil {return book{},nil}
 return b,nil
}
func (n *Node) decorate(peers []Peer){
 for i:=range peers {
  e:=n.book[n.info.Self+":"+peers[i].ID]
  peers[i].Alias=e.Alias
  peers[i].Removed=e.Removed
 }
}
func (n *Node) Edit(raw string)bool{
 var cmd struct{Owner,ID,Op,Alias string}
 if json.Unmarshal([]byte(raw),&cmd)!=nil || cmd.Owner=="" || cmd.ID=="" {return false}
 n.mu.Lock();defer n.mu.Unlock()
 if n.info.Self!=cmd.Owner || n.info.State!="Running" || n.info.Signout!="" {return false}
 found:=false
 for _,p:=range n.info.Peers{if p.ID==cmd.ID{found=true;break}}
 if !found{return false}
 k:=cmd.Owner+":"+cmd.ID
 e:=n.book[k]
 switch cmd.Op{
 case "rename":
  a:=strings.TrimSpace(cmd.Alias)
  if e.Removed || utf8.RuneCountInString(a)>64 || strings.IndexFunc(a,unicode.IsControl)>=0{return false}
  e.Alias=a
 case "remove": e.Removed=true
 case "restore": e.Removed=false
 default:return false
 }
 b:=book{}
 for id,val:=range n.book{b[id]=val}
 b[k]=e
 f,err:=os.CreateTemp(n.dir,".devices-*")
 if err!=nil{return false}
 defer os.Remove(f.Name())
 err=json.NewEncoder(f).Encode(b)
 if f.Close()!=nil || err!=nil || os.Rename(f.Name(),filepath.Join(n.dir,"address-book.json"))!=nil{return false}
 n.book=b
 n.decorate(n.info.Peers)
 if e.Removed {
  if n.info.Selected==cmd.ID{
   if n.revoke!=nil{n.revoke();n.revoke=nil}
   n.epoch++;n.dialProbe=nil
   n.info.Selected="";n.info.Local="";n.info.Check="";n.info.Route=""
  }
  if n.saved.Owner==cmd.Owner && n.saved.Peer==cmd.ID {_=n.remember("")}
  n.prune()
 }
 return true
}
