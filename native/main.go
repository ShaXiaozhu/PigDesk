// Shared C ABI for Flutter desktop and Android. No long-lived Go pointers cross it.
package main
// #include <stdlib.h>
import "C"
import (
 "crypto/pbkdf2"
 "crypto/sha256"
 "encoding/base64"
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

//export PigPassword
func PigPassword(value *C.char) C.int{
 if value==nil{return 0}
 b,err:=base64.StdEncoding.DecodeString(C.GoString(value))
 lock.Lock();defer lock.Unlock()
 if err==nil && node!=nil && node.Password(b){return 1}
 return 0
}

//export PigDerive
func PigDerive(value,salt *C.char)*C.char{
 if value==nil||salt==nil{return nil}
 s,e:=base64.StdEncoding.DecodeString(C.GoString(salt))
 if e!=nil || len(s)!=16{return nil}
 k,e:=pbkdf2.Key(sha256.New,C.GoString(value),s,200000,32)
 if e!=nil{return nil}
 return C.CString(base64.StdEncoding.EncodeToString(k))
}

//export PigAudio
func PigAudio(data *C.uchar,size C.int) C.int{
 if size<0||size>9600||size%2!=0||size>0&&data==nil{return 0}
 if mesh.Play(C.GoBytes(unsafe.Pointer(data),size)){return 1}
 return 0
}

//export PigAllowSound
func PigAllowSound(value C.int){
 lock.Lock();defer lock.Unlock()
 if node!=nil{node.AllowSound(value==1)}
}

//export PigExchange
func PigExchange(id C.int,value *C.char)*C.char{
 lock.Lock();defer lock.Unlock()
 if node==nil||value==nil{return nil}
 return C.CString(node.Exchange(int(id),C.GoString(value)))
}

//export PigLine
func PigLine(action C.int) C.int{
 lock.Lock();defer lock.Unlock()
 if node!=nil&&(action>=-3||action== -5)&&node.Line(int(action)){return 1}
 return 0
}

//export PigRelaySurvey
func PigRelaySurvey(data *C.uchar,size C.int){
 if data==nil||size<6||size>34{return}
 lock.Lock();defer lock.Unlock()
 if node!=nil{node.ReportSurvey(unsafe.Slice((*byte)(unsafe.Pointer(data)),int(size)))}
}

//export PigTimedFrame
func PigTimedFrame(ticket,ms,size,w,h,q,first C.int){
 lock.Lock();defer lock.Unlock()
 if node!=nil{node.ReportTimedFrame(int(ticket),int(ms),int(size),int(w),int(h),int(q),int(first))}
}

//export PigInk
func PigInk(src *C.uchar,size C.int,dst *C.uchar,length C.int) C.int{
 if src==nil||dst==nil||size<11||size>2097152||length<=0||length>6000000{return 0}
 if mesh.DecodeInk(unsafe.Slice((*byte)(unsafe.Pointer(src)),int(size)),unsafe.Slice((*byte)(unsafe.Pointer(dst)),int(length))){return 1}
 return 0
}
