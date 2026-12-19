package mesh

import (
 "os"
 "runtime"
 "syscall"
 "testing"
 "time"
 "unsafe"
)

// Only target a newly created EDIT control on a disposable hosted desktop.
func TestHostedUnicode(t *testing.T){
 if os.Getenv("PIGDESK_LAB")!="1"||os.Getenv("RUNNER_ENVIRONMENT")!="github-hosted"{t.Skip("hosted only")}
 runtime.LockOSThread()
 defer runtime.UnlockOSThread()
 u:=syscall.NewLazyDLL("user32.dll")
 name,_:=syscall.UTF16PtrFromString("EDIT")
 w,_,err:=u.NewProc("CreateWindowExW").Call(0,uintptr(unsafe.Pointer(name)),0,0x10c00080,20,20,360,90,0,0,0,0)
 if w==0{t.Fatal(err)}
 defer u.NewProc("DestroyWindow").Call(w)
 u.NewProc("SetForegroundWindow").Call(w)
 u.NewProc("SetFocus").Call(w)
 if h,_,_:=u.NewProc("GetForegroundWindow").Call();h!=w{t.Skip("no foreground access")}
 const want="中文PigDesk🙂"
 units,_:=syscall.UTF16FromString(want)
 for _,v:=range units[:len(units)-1]{control(6,v,0)}
 var msg [64]uintptr
 ptr:=uintptr(unsafe.Pointer(&msg[0]))
 var got [64]uint16
 for end:=time.Now().Add(2*time.Second);time.Now().Before(end);{
  if ok,_,_:=u.NewProc("PeekMessageW").Call(ptr,0,0,0,1);ok!=0{
   u.NewProc("TranslateMessage").Call(ptr)
   u.NewProc("DispatchMessageW").Call(ptr)
  }else{time.Sleep(time.Millisecond)}
  u.NewProc("GetWindowTextW").Call(w,uintptr(unsafe.Pointer(&got[0])),64)
  if syscall.UTF16ToString(got[:])==want{t.Log("Win32 EDIT received exact Unicode");return}
 }
 t.Fatal("Unicode mismatch")
}
