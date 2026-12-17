package mesh

import (
 "bufio"
 "context"
 "errors"
 "net"
 "sync"
 "time"
)

var errGreeting = errors.New("desktop greeting unavailable")

// The desktop engine speaks first. Preserve every byte for the real client.
type greeted struct {
 net.Conn
 reader *bufio.Reader
}
func (g *greeted) Read(p []byte)(int,error){return g.reader.Read(p)}

type reservation struct{
 mu sync.Mutex
 ready net.Conn
 timer *time.Timer
}

func (r *reservation) discard(){
 r.mu.Lock()
 defer r.mu.Unlock()
 if r.timer!=nil {r.timer.Stop();r.timer=nil}
 if r.ready!=nil {r.ready.Close();r.ready=nil}
}

func (r *reservation) prepare(life context.Context,dial dialer) error {
 r.discard()
 limit,cancel:=context.WithTimeout(life,9*time.Second)
 defer cancel()
 c,err:=dial(limit,nil)
 if err!=nil{return err}
 stop:=context.AfterFunc(limit,func(){c.Close()})
 defer stop()
 if err=preface(c,false);err!=nil{c.Close();return err}
 deadline,_:=limit.Deadline()
 c.SetReadDeadline(deadline)
 g:=&greeted{Conn:c,reader:bufio.NewReader(c)}
 if _,err=g.reader.Peek(1);err!=nil || !stop() {c.Close();return errGreeting}
 c.SetReadDeadline(time.Time{})
 r.mu.Lock()
 defer r.mu.Unlock()
 if life.Err()!=nil {c.Close();return life.Err()}
 r.ready=g
 r.timer=time.AfterFunc(12*time.Second,func(){
  r.mu.Lock()
  defer r.mu.Unlock()
  if r.ready==g {g.Close();r.ready=nil}
 })
 return nil
}

func (r *reservation) take() net.Conn {
 r.mu.Lock()
 defer r.mu.Unlock()
 if r.timer!=nil {r.timer.Stop();r.timer=nil}
 c:=r.ready
 r.ready=nil
 return c
}

// Retry only before forwarding anything, never replay a login or input.
func localDesktop(ctx context.Context)(net.Conn,error){
 return dialGreeting(ctx,desktop)
}
func dialGreeting(ctx context.Context,addr string)(net.Conn,error){
 for attempt:=0;attempt<3;attempt++ {
  if attempt>0 {
   select{case <-ctx.Done():return nil,ctx.Err();case <-time.After(time.Duration(attempt)*250*time.Millisecond):}
  }
  c,err:=(&net.Dialer{Timeout:time.Second}).DialContext(ctx,"tcp4",addr)
  if err!=nil{continue}
  g:=&greeted{Conn:c,reader:bufio.NewReader(c)}
  c.SetReadDeadline(time.Now().Add(1800*time.Millisecond))
  _,err=g.reader.Peek(1)
  if err==nil && ctx.Err()==nil {
   c.SetReadDeadline(time.Time{})
   return g,nil
  }
  c.Close()
 }
 return nil,errGreeting
}
