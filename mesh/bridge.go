// Package mesh provides an application-only network for PigDesk.
package mesh

import (
 "context"
 "errors"
 "fmt"
 "syscall"
 "io"
 "net"
 "net/netip"
 "sync"
 "time"
)

const desktop = "127.0.0.1:21118"
const port = "32118"

var pool = netip.MustParsePrefix("100.64.0.0/10")

// No DNS, subnet routes, or user-selected destination ports.
func target(ip netip.Addr) (string,error) {
 if !pool.Contains(ip) || ip.String()=="100.100.100.100" { return "",errors.New("invalid peer") }
 return net.JoinHostPort(ip.String(),port),nil
}

func pipe(ctx context.Context, a,b net.Conn) {
 // Keep the system socket defaults. Use the same read/write path for
 // Windows loopback, userspace TCP and buffered greeting streams.
 defer a.Close()
 defer b.Close()
 done := make(chan error,2)
 copyTo := func(dst,src net.Conn) {
  transferred,err:=io.CopyBuffer(struct{io.Writer}{dst},struct{io.Reader}{src},make([]byte,32768))
  if host,ok:=b.(*session);ok && ctx.Err()==nil && host.report!=nil {
   direction:="主控端到桌面"
   if src==b {direction="桌面到主控端"}
   reason:="流结束"
   var code syscall.Errno
   if errors.As(err,&code){reason=fmt.Sprintf("系统错误 %d",code)} else if err!=nil{reason="传输中断"}
   host.report(fmt.Sprintf("%s · %s · %d 字节",direction,reason,transferred))
  }
  if cw,ok:=dst.(interface{CloseWrite() error}); ok && err==nil { err=cw.CloseWrite() }
  done<-err
 }
 go copyTo(a,b)
 go copyTo(b,a)
 select {
 case <-ctx.Done():return
 case err:=<-done:if err!=nil{return}
 }
 select {case <-ctx.Done():case <-done:case <-time.After(5*time.Second):}
}

type dialer func(context.Context,net.Conn)(net.Conn,error)

func serve(ctx context.Context,l net.Listener,dial dialer) error {
 var wg sync.WaitGroup
 defer wg.Wait()
 ctx,cancel:=context.WithCancel(ctx)
 defer cancel()
 stop:=context.AfterFunc(ctx,func(){l.Close()})
 defer stop()
 defer l.Close()
 slots:=make(chan struct{},4)
 for {
  c,err:=l.Accept()
  if err!=nil{return err}
  select {case slots<-struct{}{}:default:c.Close();continue}
  wg.Add(1)
  go func(){
   defer wg.Done()
   defer func(){<-slots}()
   defer c.Close()
   timeout,finish:=context.WithTimeout(ctx,12*time.Second)
   dst,err:=dial(timeout,c)
   defer finish()
   if err==nil {pipe(ctx,c,dst)}
  }()
 }
}
