// Shared C ABI for Flutter desktop and Android. No long-lived Go pointers cross it.
package main
// #include <stdlib.h>
import "C"
import (
 "sync"
 "unsafe"
 "github.com/ShaXiaozhu/PigDesk/mesh"
)
var lock sync.Mutex
var node *mesh.Node

//export PigStart
func PigStart(path *C.char,host C.int) C.int{
 lock.Lock();defer lock.Unlock()
 if node!=nil||path==nil{return 0}
 var err error
 node,err=mesh.New(C.GoString(path),host!=0)
 if err!=nil{return 0}
 return 1
}

//export PigStatus
func PigStatus()*C.char{
 lock.Lock();defer lock.Unlock()
 if node==nil{return C.CString("{}")}
 return C.CString(node.JSON())
}

//export PigFree
func PigFree(p *C.char){C.free(unsafe.Pointer(p))}

//export PigSelect
func PigSelect(id *C.char) C.int{
 lock.Lock();defer lock.Unlock()
 if node!=nil && id!=nil && node.Select(C.GoString(id)){return 1}
 return 0
}

//export PigStop
func PigStop(){
 lock.Lock()
 old:=node
 if old!=nil {old.Close();node=nil}
 lock.Unlock()
}
func main(){}

//export PigProbe
func PigProbe() C.int {
    lock.Lock()
    defer lock.Unlock()
    if node!=nil && node.Probe(){return 1}
    return 0
}

//export PigMode
func PigMode(host C.int) {
 lock.Lock(); defer lock.Unlock()
 if node!=nil { node.SetHost(host!=0) }
}

//export PigLogout
func PigLogout(){
 lock.Lock();defer lock.Unlock()
 if node!=nil {node.Logout()}
}

//export PigEditDevice
func PigEditDevice(cmd *C.char) C.int{
 lock.Lock();defer lock.Unlock()
 if node!=nil && cmd!=nil && node.Edit(C.GoString(cmd)){return 1}
 return 0
}
