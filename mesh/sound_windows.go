package mesh

import (
 "sync"
 "github.com/gen2brain/malgo"
)

// A bounded FIFO keeps stale audio from accumulating behind a slow route.
type fifo struct{sync.Mutex; data []byte}
func(q *fifo)add(p []byte){
 q.Lock();defer q.Unlock()
 q.data=append(q.data,p...)
 if len(q.data)>9600{q.data=q.data[len(q.data)-9600:]}
}
func(q *fifo)take()[]byte{q.Lock();defer q.Unlock();b:=q.data;q.data=nil;return b}
func(q *fifo)fill(out []byte){
 q.Lock();defer q.Unlock()
 clear(out);q.data=q.data[copy(out,q.data):]
}
func audioDevice(loop bool,q *fifo)(func(),error){
 ctx,err:=malgo.InitContext([]malgo.Backend{malgo.BackendWasapi},malgo.ContextConfig{},nil)
 if err!=nil{return nil,err}
 free:=func(){ctx.Uninit();ctx.Free()}
 kind:=malgo.Playback
 if loop{kind=malgo.Loopback}
 cfg:=malgo.DefaultDeviceConfig(kind)
 cfg.SampleRate=24000
 cfg.Playback.Channels=1;cfg.Playback.Format=malgo.FormatS16
 cfg.Capture.Channels=1;cfg.Capture.Format=malgo.FormatS16
 cb:=malgo.DeviceCallbacks{Data:func(out,in []byte,frames uint32){
  if loop{q.add(in)}else{q.fill(out)}
 }}
 d,err:=malgo.InitDevice(ctx.Context,cfg,cb)
 if err!=nil{free();return nil,err}
 stop:=func(){d.Uninit();free()}
 if err=d.Start();err!=nil{stop();return nil,err}
 return stop,nil
}
func loopback()(func()[]byte,func(),error){
 q:=&fifo{}
 stop,e:=audioDevice(true,q)
 return q.take,stop,e
}
var playback struct{sync.Mutex;stop func();q fifo}
func Play(p []byte)bool{
 playback.Lock();defer playback.Unlock()
 if len(p)==0{
  if playback.stop!=nil{playback.stop();playback.stop=nil}
  playback.q.take()
  return true
 }
 if playback.stop==nil{
  stop,e:=audioDevice(false,&playback.q);if e!=nil{return false}
  playback.stop=stop
 }
 playback.q.add(p);return true
}
