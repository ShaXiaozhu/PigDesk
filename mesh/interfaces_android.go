package mesh

/*
#include <stddef.h>
#include <ifaddrs.h>
#include <net/if.h>
#include <netinet/in.h>
static void *pd_ip(struct sockaddr *sa) {
    if (!sa) return NULL;
    if (sa->sa_family == AF_INET) return &((struct sockaddr_in*)sa)->sin_addr;
    if (sa->sa_family == AF_INET6) return &((struct sockaddr_in6*)sa)->sin6_addr;
    return NULL;
}
*/
import "C"

import (
 "errors"
 "net"
 "tailscale.com/net/netmon"
)

// Bionic can enumerate app-visible addresses on Android 11+ even when
// Go's direct route-netlink query is denied. Supply addresses as well.
func init() { netmon.RegisterInterfaceGetter(androidInterfaces) }

func androidInterfaces() ([]netmon.Interface, error) {
 var head *C.struct_ifaddrs
 if rc,err:=C.getifaddrs(&head); rc!=0 {return nil,err}
 defer C.freeifaddrs(head)
 var result []netmon.Interface
 indices:=map[string]int{}
 for a:=head;a!=nil;a=a.ifa_next {
  ip:=C.pd_ip(a.ifa_addr)
  if ip==nil || a.ifa_name==nil {continue}
  size:=C.int(4)
  if a.ifa_addr.sa_family==C.AF_INET6 {size=16}
  mask:=net.CIDRMask(int(size)*8,int(size)*8)
  if m:=C.pd_ip(a.ifa_netmask);m!=nil && a.ifa_netmask.sa_family==a.ifa_addr.sa_family {
   mask=net.IPMask(C.GoBytes(m,size))
  }
  name:=C.GoString(a.ifa_name)
  i,ok:=indices[name]
  if !ok {
   i=len(result)
   indices[name]=i
   var flags net.Flags
   if a.ifa_flags&C.IFF_UP!=0 {flags|=net.FlagUp}
   if a.ifa_flags&C.IFF_LOOPBACK!=0 {flags|=net.FlagLoopback}
   if a.ifa_flags&C.IFF_MULTICAST!=0 {flags|=net.FlagMulticast}
   if a.ifa_flags&C.IFF_BROADCAST!=0 {flags|=net.FlagBroadcast}
   if a.ifa_flags&C.IFF_POINTOPOINT!=0 {flags|=net.FlagPointToPoint}
   result=append(result,netmon.Interface{Interface:&net.Interface{
    Index:int(C.if_nametoindex(a.ifa_name)),Name:name,Flags:flags}})
  }
  result[i].AltAddrs=append(result[i].AltAddrs,&net.IPNet{IP:net.IP(C.GoBytes(ip,size)),Mask:mask})
 }
 if len(result)==0 {return nil,errors.New("no visible Android network interfaces")}
 return result,nil
}
