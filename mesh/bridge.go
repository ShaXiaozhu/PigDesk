// Package mesh provides an application-only network for PigDesk.
package mesh

import (
 "context"
 "errors"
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
 // Limit local socket buffering without dropping encrypted bytes.
 for _,c:=range []net.Conn{a,b}{
  if tcp,ok:=c.(*net.TCPConn);ok {
   _=tcp.SetNoDelay(true)
   _=tcp.SetReadBuffer(65536)
   _=tcp.SetWriteBuffer(65536)
  }
 }
 defer a.Close()
 defer b.Close()
 done := make(chan error,2)
 copyTo := func(dst,src net.Conn) {
  _,err:=io.Copy(dst,src)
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
   finish()
   if err==nil {pipe(ctx,c,dst)}
  }()
 }
}
