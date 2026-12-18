// PigDesk portable updater. Executed from a private temporary directory.
package main

import (
 "archive/zip"
 "bytes"
 "crypto/ed25519"
 "crypto/sha256"
 "encoding/base64"
 "fmt"
 "io"
 "os"
 "os/exec"
 "path/filepath"
 "regexp"
 "strconv"
 "strings"
 "syscall"
 "time"
 "unsafe"
)

func require(ok bool) { if !ok { panic("update rejected") } }
func must(err error) { if err != nil { panic(err) } }

func extract(root, stage, file, version, encoded string) []string {
 pub,err:=os.ReadFile(filepath.Join(root,"pigdesk.pub")); must(err)
 sig,err:=base64.StdEncoding.DecodeString(encoded); must(err)
 require(len(pub)==32 && regexp.MustCompile("^0[.]1[.][0-9]{1,5}([+]1)?$").MatchString(version))
 data,err:=os.ReadFile(file);must(err)
 msg:=fmt.Sprintf("PigDesk/%s/%x",version,sha256.Sum256(data))
 require(ed25519.Verify(pub,[]byte(msg),sig))
 z,err:=zip.NewReader(bytes.NewReader(data),int64(len(data)));must(err)
 var names []string
 var total uint64
 for _,f:=range z.File {
  n:=filepath.FromSlash(f.Name)
  require(filepath.IsLocal(n) && filepath.Clean(n)==n && !strings.Contains(n,":") && f.Mode().IsRegular())
  require(f.UncompressedSize64<500<<20)
  total+=f.UncompressedSize64;require(total<1<<30)
  target:=filepath.Join(stage,n)
  must(os.MkdirAll(filepath.Dir(target),0700))
  out,err:=os.OpenFile(target,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);must(err)
  r,err:=f.Open();must(err)
  _,err=io.Copy(out,r); closeErr:=out.Close();r.Close();must(err);must(closeErr)
  names=append(names,n)
 }
 for _,n:=range []string{"pigupdate.exe","pigdesk.exe","pigdesk.dll","data/app.so"} {
  info,e:=os.Stat(filepath.Join(stage,n));must(e);require(info.Size()>0)
 }
 key,err:=os.ReadFile(filepath.Join(stage,"pigdesk.pub"));must(err);require(bytes.Equal(key,pub))
 return names
}

func launch(root string) error {
 cmd:=exec.Command(filepath.Join(root,"pigdesk.exe"))
 cmd.Dir=root
 return cmd.Start()
}
func apply(root, stage string, names []string) {
 backup,err:=os.MkdirTemp(root,".pig-backup-");must(err)
 var moved,installed []string
 ok:=false
 defer func(){
  if ok { return }
  for _,n:=range installed { os.Remove(filepath.Join(root,n)) }
  for _,n:=range moved { os.Rename(filepath.Join(backup,n),filepath.Join(root,n)) }
 }()
 for _,n:=range names {
  dst:=filepath.Join(root,n)
  for p:=filepath.Dir(dst); p!=root; p=filepath.Dir(p) {
   info,e:=os.Lstat(p)
   require(os.IsNotExist(e) || (e==nil && info.IsDir() && info.Mode()&os.ModeSymlink==0))
  }
  info,e:=os.Lstat(dst)
  if os.IsNotExist(e) { continue }
  must(e);require(info.Mode().IsRegular())
  old:=filepath.Join(backup,n)
  must(os.MkdirAll(filepath.Dir(old),0700))
  for i:=0;i<30;i++ {
   e=os.Rename(dst,old); if e==nil { break };time.Sleep(150*time.Millisecond)
  }
  must(e);moved=append(moved,n)
 }
 for _,n:=range names {
  dst:=filepath.Join(root,n)
  must(os.MkdirAll(filepath.Dir(dst),0700))
  must(os.Rename(filepath.Join(stage,n),dst)); installed=append(installed,n)
 }
 must(launch(root));ok=true
 os.RemoveAll(backup)
}
func main(){
 a:=os.Args
 if len(a)!=8 { os.Exit(2) }
 defer func(){
  if recover()!=nil {
   if a[1]=="apply" {
    notice:="Update failed. Close all PigDesk windows, reopen the app and try again."
    if a[7]=="hans"{notice="更新失败。请关闭所有 PigDesk 窗口，重新打开后重试。"}
    if a[7]=="hant"{notice="更新失敗。請關閉所有 PigDesk 視窗，重新開啟後再試。"}
    msg,_:=syscall.UTF16PtrFromString(notice)
    title,_:=syscall.UTF16PtrFromString("PigDesk")
    syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0,uintptr(unsafe.Pointer(msg)),uintptr(unsafe.Pointer(title)),16)
   }
   os.Exit(1)
  }
 }()
 root:=filepath.Clean(a[2]);require(filepath.IsAbs(root) && filepath.Dir(root)!=root)
 stage,err:=os.MkdirTemp(root,".pig-stage-");must(err);defer os.RemoveAll(stage)
 names:=extract(root,stage,a[3],a[4],a[5])
 if a[1]=="check" { return }
 require(a[1]=="apply")
 id,err:=strconv.ParseUint(a[6],10,32);must(err)
 handle,e:=syscall.OpenProcess(0x100000,false,uint32(id))
 if e==nil {
  status,e:=syscall.WaitForSingleObject(handle,30000);syscall.CloseHandle(handle)
  must(e);require(status==0)
 } else { require(e==syscall.Errno(87)) }
 apply(root,stage,names)
}
