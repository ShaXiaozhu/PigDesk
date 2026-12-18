package mesh

import (
 "bufio"
 "context"
 "io"
 "crypto/subtle"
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

func localAccess(c net.Conn,ticket [32]byte)bool{
 var got [32]byte
 c.SetReadDeadline(time.Now().Add(3*time.Second))
 defer c.SetReadDeadline(time.Time{})
 _,err:=io.ReadFull(c,got[:])
 return err==nil && subtle.ConstantTimeCompare(ticket[:],got[:])==1
}

func (r *reservation) needsPassword()bool{
 r.mu.Lock()
 defer r.mu.Unlock()
 g,ok:=r.ready.(*greeted)
 if !ok{return true}
 first,err:=g.reader.Peek(1)
 return err!=nil || first[0]!=0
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

