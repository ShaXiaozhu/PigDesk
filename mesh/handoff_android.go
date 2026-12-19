package mesh

import "net"

func init(){
 mobileLinks=func()map[string]bool{
  list,err:=androidInterfaces()
  if err!=nil{return nil}
  links:=make(map[string]bool)
  for _,iface:=range list{
   if iface.Interface==nil||iface.Interface.Flags&net.FlagUp==0||iface.Interface.Flags&net.FlagLoopback!=0{continue}
   for _,addr:=range iface.AltAddrs{
    prefix,ok:=addr.(*net.IPNet)
    if !ok||!prefix.IP.IsGlobalUnicast(){continue}
    links[iface.Interface.Name+"/"+prefix.IP.String()]=true
   }
  }
  return links
 }
}
