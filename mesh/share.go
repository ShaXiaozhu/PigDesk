package mesh

import (
 "crypto/hmac"
 "crypto/sha256"
 "crypto/rand"
 "encoding/binary"
 "io"
 "net"
 "time"
)

// A stalled accessibility provider must never stall video or spawn unbounded workers.
var readLiveArrow func(display)[5]byte
var focusSlot=make(chan struct{},1)

type editQuery struct{
 id,x,y uint16
 strict bool
}
// Replies 2 and 3 are point-verified non-edit and edit respectively.
// Zero is inconclusive. Legacy controllers still expect a boolean.
var editableAt=func(x,y uint16)byte{return 0}
func probeFocus(q editQuery,done <-chan struct{},out chan<- [3]byte){
 select{case <-done:return;case <-time.After(125*time.Millisecond):}
 select{case focusSlot<-struct{}{}:default:return}
 defer func(){<-focusSlot}()
 var reply [3]byte
 binary.BigEndian.PutUint16(reply[:2],q.id)
 reply[2]=editableAt(q.x,q.y)
 if !q.strict{if reply[2]==3{reply[2]=1}else{reply[2]=0}}
 select{case out<-reply:case <-done:default:}
}

func(n *Node) Password(b []byte) bool {
 if len(b)!=48 && len(b)!=0{return false}
 n.mu.Lock();defer n.mu.Unlock()
 n.configured=true
 n.pass=append([]byte(nil),b...)
 for c:=range n.sessions{c.Close();delete(n.sessions,c)}
 return true
}

func proof(key,nonce []byte)[]byte{
 h:=hmac.New(sha256.New,key)
 h.Write(nonce)
 return h.Sum(nil)
}

// Only reachable after same-owner verification on the userspace network.
// Send a fresh challenge per connection. No input or pixels before verification.
func(n *Node)share(c,peer net.Conn,id string,pass []byte){
 var frames captureState
 if r,ok:=any(&frames).(interface{releaseSurface()});ok{defer r.releaseSurface()}
 n.stream(c,peer,id,pass,frames.capture,control)
}
// A quiet press can be captured before Windows repaints. Insert at
// most one inexpensive check halfway through the 60 Hz interval. Keep
// the original deadline if that check still sees an unchanged desktop.
func repaintCheck(anchor time.Time, period, cost time.Duration, burst bool, pending time.Time)(time.Time,time.Time){
 regular:=anchor.Add(min(period,time.Second/60))
 if !pending.IsZero(){
  if pending.Before(regular){regular=pending}
  return regular,time.Time{}
 }
 if burst&&cost<=6*time.Millisecond&&period>=time.Second/60{
  return anchor.Add(time.Second/120),regular
 }
 return regular,time.Time{}
}

func(n *Node)stream(c,peer net.Conn,id string,pass []byte,grab func(video)[]byte,input func(byte,uint16,uint16)){
 defer c.Close()
 c.SetDeadline(time.Now().Add(20*time.Second))
 // Ownership was established by WhoIs. The nonce echo only confirms readiness.
 var greeting [49]byte
 challenge:=greeting[1:]
 if len(pass)==48 {greeting[0]=1;copy(challenge[:16],pass[:16])} else if len(pass)!=0{return}
 if _,e:=rand.Read(challenge[16:]);e!=nil{return}
 if _,e:=c.Write(greeting[:]);e!=nil{return}
 var response [32]byte
 if _,e:=io.ReadFull(c,response[:]);e!=nil{return}
 expected:=challenge[16:]
 if greeting[0]==1 {expected=proof(pass[16:],challenge)}
 if !hmac.Equal(response[:],expected){
  c.Write([]byte{0});return
 }
 n.mu.Lock()
 if !n.configured || n.sessions[peer]!=id || !n.allowed(id) || n.active || !hmac.Equal(n.pass,pass){n.mu.Unlock();return}
 n.active=true;n.serial++
 n.mu.Unlock()
 alert:=pathAlert{wake:make(chan struct{},1)}
 defer n.reversePath(peer,id,alert.wake)()
 pairs,endPairs:=n.pairedSession(peer,id)
 defer endPairs()
 defer func(){n.mu.Lock();n.active=false;n.info.Channel=0;n.info.Pending=0;n.inbox=nil;n.outbox=nil;n.mu.Unlock()}()
 if _,e:=c.Write([]byte{1});e!=nil{return}
 c.SetDeadline(time.Time{})
 var negotiated,wantSound,wantTiming,relayed,wantAtlas,wantArrow,wantScroll,wantBands,wantPNG,wantReuse bool
 initial:=make(chan struct{},1)
 preset:=1
 var stamp uint16
 var allowNarrow,allowPatchBase,allowSparse,allowInk,allowRevisit,allowTiles bool
 var refreshToken byte
 var refreshAfter time.Time
 var fastTrials,allowPlanes,allowVertical,allowFastMasks bool
 var requested options
 var current,bounds display
 defer endEncode()
 ack:=make(chan deliveryNotice,32)
 changed:=make(chan struct{},1)
 interaction:=make(chan struct{},1)
 var inputID,sentID uint16
 var inputSequence uint64
 done:=make(chan struct{})
 defer close(done)
 surveyResults:=make(chan []byte,1)
 focusResults:=make(chan [3]byte,1)
 var focusRequest editQuery
 stopped:=make(chan struct{})
 go func(){
  defer c.Close()
  defer close(stopped)
  var held,clicked bool
  var nextPathWake time.Time
  var clickX,clickY uint16
  defer func(){if held{input(9,0,0)}}()
  var b [5]byte
  for {
   c.SetReadDeadline(time.Now().Add(25*time.Second))
   if _,err:=io.ReadFull(c,b[:]);err!=nil{return}
   // Capability bit 64 allows a two-byte correlation ID on selected
   // input events. Legacy clients keep the five-byte event format.
   var tag uint16
   if b[0]&128!=0{
    b[0]&=127
    if !(b[0]>=3&&b[0]<=7||b[0]==13){return}
    var extra [2]byte
    if _,err:=io.ReadFull(c,extra[:]);err!=nil{return}
    tag=binary.BigEndian.Uint16(extra[:])
   }
   if b[0]==15{
    length:=binary.BigEndian.Uint32(b[1:])
    if length==0||length>maxPost{return}
    msg:=make([]byte,length)
    if _,e:=io.ReadFull(c,msg);e!=nil||!validNote(msg){return}
    n.mu.Lock()
    ok:=n.sessions[peer]==id && n.allowed(id) && n.info.Channel!=0
    if ok && len(n.inbox)<32 && (len(msg)<16384||len(n.inbox)<8){
     n.inbox=append(n.inbox,msg);n.info.Pending=len(n.inbox)
    }else{ok=false}
    n.mu.Unlock()
    if !ok{return}
    continue
   }
   // Reserved display 253 with the legacy PNG prelude is ignored by
   // older band senders. Keep progress and final ACKs strictly ordered.
   timed:=b[1]==252&&b[3]!=0
   if b[0]==0||b[0]==12&&(timed||b[1]==253&&b[3]==0)&&b[2]!=0&&b[4]==25{
    notice:=deliveryNotice{at:time.Now()}
    if b[0]!=0{notice.units=b[2];notice.span=b[3]}
    select{case ack<-notice:case <-done:return}
    continue
   }
   n.mu.Lock()
   valid:=n.sessions[peer]==id && n.allowed(id)
   if valid && b[0]==10 {
    if int(b[1])<len(profiles) && b[2]<=1{
     if !negotiated{initial<-struct{}{}}
     negotiated=true;preset=int(b[1]);wantSound=b[2]==1;stamp=binary.BigEndian.Uint16(b[3:])
    }
   }else if valid && b[0]==11{
    requested.width=int(binary.BigEndian.Uint16(b[1:]))
    requested.height=int(binary.BigEndian.Uint16(b[3:]))
   }else if valid && b[0]==12{
    // A capability prelude followed by the legacy flags keeps the
    // first frame compatible with v143, which only understands flag 9.
    // The existing PNG prelude is a no-op for v147 once negotiated.
    // Reserve display 255 (not a valid index) for one tagged full refresh.
    if b[4]==25{
     // Display 250 in the legacy PNG prelude opts into one bounded
     // type-22 response. Older hosts ignore this reserved display.
     if b[1]==250&&wantReuse&&relayed&&allowFastMasks{
      n.offerSurveyLocked(peer,int(binary.BigEndian.Uint16(b[2:])),done,surveyResults)
     }
     if b[1]==251&&valid&&wantReuse{offerPair(pairs,int(binary.BigEndian.Uint16(b[2:]))) }
     if b[1]==254&&b[2]==10&&b[3]==0&&wantReuse{allowFastMasks=true}
     if b[1]==254&&b[2]==9&&b[3]==0&&wantReuse{allowVertical=true}
     if b[1]==254&&b[2]==8&&b[3]==0&&wantReuse{allowPlanes=true}
     if b[1]==254&&b[2]==7&&b[3]==0&&wantReuse{fastTrials=true}
     if b[1]==254&&b[2]==6&&b[3]==0&&wantReuse{allowTiles=true}
     if b[1]==254&&b[2]==5&&b[3]==0&&wantReuse{allowRevisit=true}
     if b[1]==254&&b[2]==4&&b[3]==0&&wantReuse{allowInk=true}
     if b[1]==254&&b[2]==3&&b[3]==0&&wantReuse{allowSparse=true}
     if b[1]==254&&b[2]==2&&b[3]==0&&wantReuse{allowPatchBase=true}
     if b[1]==254&&b[2]==1&&b[3]==0&&wantReuse{allowNarrow=true}
     if b[1]==255&&b[2]!=0&&b[3]==0&&wantReuse&&wantTiming&&requested.adaptive&&requested.patch&&!requested.avc&&time.Now().After(refreshAfter){
      refreshToken=b[2]
      interval:=3*time.Second
      if fastTrials{interval=800*time.Millisecond}
      refreshAfter=time.Now().Add(interval)
      select{case changed<-struct{}{}:default:}
     }
     wantPNG=true;n.mu.Unlock();continue
    }
    wantReuse=b[4]==63
    if b[4]!=9{wantPNG=b[4]==31||wantReuse}
    wantBands=b[4]==9||b[4]==15||b[4]==31||wantReuse
    if b[4]==1||b[4]==3||b[4]==7||wantBands{n.info.Channel=n.serial}
    wantArrow=b[4]==3||b[4]==7||b[4]==15||b[4]==31||wantReuse
    wantScroll=b[4]==7||b[4]==15||b[4]==31||wantReuse
    requested.extended=true;requested.index=int(b[1]);requested.fps=int(b[2])
    requested.avc=b[3]&1!=0;requested.hide=b[3]&2!=0;requested.fast=b[3]&4!=0
    requested.patch=requested.fast&&b[3]&8!=0
    requested.adaptive=requested.fast&&b[3]&16!=0
    wantTiming=b[3]&32!=0
    // Wake the verified host on direct-to-relay fallback, even when no
    // video credit is pending. Use a local
    // throttle for repeated status transitions.
    if !relayed&&b[3]&64!=0&&time.Now().After(nextPathWake){
     nextPathWake=time.Now().Add(12*time.Second)
     select{case alert.wake<-struct{}{}:default:}
    }
    relayed=b[3]&64!=0
    wantAtlas=b[3]&128!=0
   }else if valid && b[0]==16{
    if clicked{
     focusRequest=editQuery{binary.BigEndian.Uint16(b[1:]),clickX,clickY,binary.BigEndian.Uint16(b[3:])==1}
     clicked=false
    }
   }else if valid{if b[0]==2{held=true}else if b[0]==3||b[0]==9{held=false};x,y:=binary.BigEndian.Uint16(b[1:]),binary.BigEndian.Uint16(b[3:])
    if b[0]>=1 && b[0]<=4{
     x=coord(x,current.x,current.w,bounds.x,bounds.w)
     y=coord(y,current.y,current.h,bounds.y,bounds.h)
    }
    clicked=b[0]==3
    if clicked{clickX,clickY=x,y}
    input(b[0],x,y)
    if tag!=0{inputID=tag}
    // A press or pressed motion can repaint before the tagged release.
    // Invalidate a stale staged frame on the same events that wake capture.
    if repaintInput(b[0],held){
     inputSequence++
     if allowSparse{refreshToken=0}
     select{case interaction<-struct{}{}:default:}
    }
    select{case changed<-struct{}{}:default:}
   }
   n.mu.Unlock()
   if !valid{return}
  }
 }()
 // New clients coalesce proof and display settings. Older clients may
 // wait for the first frame, so never wait an RTT for missing options.
 select{case <-initial:case <-stopped:return;case <-time.After(18*time.Millisecond):}
 var drain func()[]byte
 var stop func()
 defer func(){if stop!=nil{stop()}}()
 var failed bool
 var last [4]byte
 var next,refresh time.Time
 var list []display
 var area display
 var prev string
 var priorBands,priorPNG,mustFinish bool
 var encoding bool
 var period time.Duration
 var window frameWindow
 var guard linkGuard
 var wire videoWriter
 var transport relayWriter
 var arrow,lastArrow [5]byte
 var lastVideo,lastBurst,recheck time.Time
 var idle,forceDrain,canPreview bool
 var discardedProgress bool
 var maxGate,maxCapture time.Duration
 // Apply final ACKs at their measured arrival times, including while
 // waiting for the next capture. This avoids treating a delivered frame
 // as outstanding during an input wake and delaying a quiet click.
 acknowledge:=func(at time.Time){
  forceDrain=false
  // Progress has no frame identifier. The discarded frame never gets a
  // final ACK, and its late reports can precede the resumed frame's ACK.
  // That ordered final ACK is the first unambiguous boundary again.
  discardedProgress=false
  slot:=window.slots[window.head]
  if guard.relay{alert.observe(slot.sent,at)}
  guard.observe(slot.sent,at,slot.size)
  window.pop(at)
 }
 advance:=func(notice deliveryNotice)bool{return !discardedProgress&&guard.advance(&window,notice)}
 for frame:=0;;frame++{
  gateStart:=time.Now()
  preview,interactive:=false,false
  for window.count>0{
   var notice deliveryNotice
   select{case notice=<-ack:default:}
   if notice.units!=0{
    if advance(notice){forceDrain=false;break}
    continue
   }
   now:=notice.at
   if now.IsZero(){
    if !window.blocked()&&!guard.drain(&window){break}
    if canPreview&&!forceDrain&&guard.preview(&window)&&time.Since(window.slots[window.head].sent)<10*time.Second{
     preview=true;break
    }
   }
   at:=now
   if at.IsZero(){
    // Service control traffic on the same ordered writer while video
    // credits are exhausted. Control packets never consume a video ACK.
    timeout:=time.NewTimer(12*time.Second)
    pulse:=time.NewTicker(40*time.Millisecond)
    var urgent <-chan struct{}
    if canPreview&&(!forceDrain||guard.inputFrame(&window,time.Now()))&&guard.interactive(&window){urgent=interaction}
    waitCredit:=func()bool{
     defer timeout.Stop()
     defer pulse.Stop()
     for{
      select{
      case notice=<-ack:at=notice.at;return true
      case <-urgent:
       if (!forceDrain||guard.inputFrame(&window,time.Now()))&&time.Since(window.slots[window.head].sent)<10*time.Second{
        preview,interactive=true,true
        return true
       }
       urgent=nil
      case <-stopped:return false
      case <-timeout.C:return false
      case <-pulse.C:
       n.mu.Lock()
       valid:=n.sessions[peer]==id&&n.allowed(id)
       token:=focusRequest
       focusRequest=editQuery{}
       live:=wantArrow&&wantAtlas&&requested.patch&&requested.adaptive&&!requested.avc&&!requested.hide
       report:=negotiated
       echo:=stamp
       n.mu.Unlock()
       if !valid{return false}
       if sendSurvey(c,surveyResults)!=nil{return false}
       if token.id!=0{go probeFocus(token,done,focusResults)}
       select{
       case result:=<-focusResults:
        if packet(c,6,result[:])!=nil{return false}
       default:
       }
       if report&&binary.BigEndian.Uint16(last[2:])!=echo{
        binary.BigEndian.PutUint16(last[2:],echo)
        if packet(c,2,last[:])!=nil{return false}
       }
       if live&&readLiveArrow!=nil&&current.w>0{
        pos:=readLiveArrow(current)
        if pos!=lastArrow{
         if packet(c,10,pos[:])!=nil{return false}
         lastArrow=pos
        }
       }
      }
     }
    }
    if !waitCredit(){return}
    if preview{break}
    if notice.units!=0{
     if advance(notice){forceDrain=false;break}
     continue
    }
   }
   acknowledge(at)
  }
  maxGate=max(maxGate,time.Since(gateStart))
  n.mu.Lock()
  automatic:=requested.fps==0
  n.mu.Unlock()
  // Permit one early input slot per burst, on both verified direct and
  // relay paths. Consume final ACKs even during the cadence wait so a
  // previously sent but already delivered image does not occupy credit.
  // The deadline is always based on the last actual capture.
  slot:=inputSlot(guard,&window,time.Since(lastBurst))
  target:=next
  if interactive{target=inputDeadline(next,period,slot,automatic)}
  woke:=false
  for wait:=time.Until(target);wait>0;wait=time.Until(target){
   var wake,click <-chan struct{}
   if automatic&&!interactive{
    if idle&&!woke&&time.Since(lastVideo)>=period{wake=changed}
    if guard.enabled&&period>slot{click=interaction}
   }
   var delivered <-chan deliveryNotice
   if window.count>0{delivered=ack}
   timer:=time.NewTimer(wait)
   select{
   case <-timer.C:
   case notice:=<-delivered:
    // A progress report may promote an already admitted preview,
    // but never retires credit. Final ACKs can remove the need for
    // a preview completely before the capture starts.
    if notice.units==0&&!notice.at.IsZero(){
     acknowledge(notice.at)
     if preview&&!window.blocked()&&!guard.drain(&window){preview=false}
    }else if preview&&advance(notice){preview=false;forceDrain=false}
    slot=inputSlot(guard,&window,time.Since(lastBurst))
    if interactive{target=inputDeadline(next,period,slot,automatic)}
   case <-click:
    interactive=true
    slot=inputSlot(guard,&window,time.Since(lastBurst))
    target=inputDeadline(next,period,slot,automatic)
   case <-wake:
    woke=true
    select{case <-interaction:interactive=true;default:}
    slot=time.Second/60
    if interactive{slot=inputSlot(guard,&window,time.Since(lastBurst))}
    target=inputDeadline(next,period,slot,automatic)
   case <-stopped:timer.Stop();return
   }
   timer.Stop()
   // A timed out wait exits because target is now in the past.
  }
  select{case <-changed:default:}
  n.mu.Lock()
  select{case <-interaction:interactive=true;default:}
  burst:=interactive&&automatic&&slot<time.Second/60&&slot<period
  if burst{lastBurst=time.Now()}
  if interactive&&preview&&guard.inputFrame(&window,time.Now()){preview=false}
  capturedSequence:=inputSequence
  feedback:=inputID
  valid:=n.sessions[peer]==id && n.allowed(id)
  channel:=n.info.Channel
  var post []byte
  if channel!=0&&len(n.outbox)>0{post=n.outbox[0];n.outbox=n.outbox[1:]}
  token:=focusRequest
  focusRequest=editQuery{}
  timing,relay,atlas,separate,scroll:=wantTiming,relayed,wantAtlas,wantArrow,wantScroll
  patchBase:=allowPatchBase&&wantReuse
  ink:=allowInk&&wantReuse&&relayed
  planes:=ink&&allowPlanes
  allowRows:=allowVertical
  masks:=planes&&allowRows&&allowFastMasks
  tiles:=ink&&allowTiles
  revisit:=ink&&allowRevisit
  sparse:=allowSparse&&patchBase&&relayed
  bands,lossless,reuse,narrow:=wantBands,wantPNG,wantReuse,allowNarrow
  quickProbe:=fastTrials
  var probe byte
  if !preview&&refreshToken!=0{
   if wantReuse&&wantTiming&&requested.adaptive&&requested.patch&&!requested.avc&&wantAtlas{probe=refreshToken}
   refreshToken=0
  }
  opts:=requested
  idx,report,audio,allowed,echo:=preset,negotiated,wantSound,n.info.AllowSound,stamp
  n.mu.Unlock()
  if !valid{return}
  if sendSurvey(c,surveyResults)!=nil{return}
  select{
  case result:=<-focusResults:
   if packet(c,6,result[:])!=nil{return}
  default:
  }
  if token.id!=0{go probeFocus(token,done,focusResults)}
  if time.Now().After(refresh){
   list,area=screens()
   refresh=time.Now().Add(time.Second)
  }
  if len(list)==0{area=display{0,0,1920,1080};list=[]display{area}}
  p,layout:=opts.resolve(list,profiles[idx])
  p.atlas=atlas&&p.patch&&!p.avc
  p.scroll=scroll&&p.atlas&&p.adaptive
  p.tiles=tiles&&p.scroll
  if separate&&p.atlas&&!p.hide&&p.adaptive{p.cursor=&arrow}else{arrow=[5]byte{}}
  period=time.Second/time.Duration(p.fps)
  next=time.Now().Add(period)
  guard.configure(p.patch&&p.adaptive&&!p.avc,relay,time.Now())
  idle=false
  state:=byte(0)
  if !audio||!allowed{
   if stop!=nil{stop();stop=nil}
   failed=false
   if audio{state=2}
  }else{
   if stop==nil && !failed{
    var err error
    drain,stop,err=loopback()
    failed=err!=nil
   }
   state=1
   if failed{state=3}
  }
  status:=[4]byte{byte(idx),state,byte(echo>>8),byte(echo)}
  if report && (status!=last||frame==0||frame%30==0){
   if timing{
    var detail [8]byte
    copy(detail[:],status[:])
    binary.BigEndian.PutUint16(detail[4:6],uint16(min(65535,maxCapture.Milliseconds())))
    binary.BigEndian.PutUint16(detail[6:],uint16(min(65535,maxGate.Milliseconds())))
    if packet(c,2,detail[:])!=nil{return}
   }else if packet(c,2,status[:])!=nil{return}
   maxGate,maxCapture=0,0
   last=status
  }
  if stop!=nil{
   if pcm:=drain();len(pcm)>0{
    n.mu.Lock();ok:=n.info.AllowSound&&n.allowed(id)&&n.sessions[peer]==id;n.mu.Unlock()
    if ok&&packet(c,1,pcm)!=nil{return}
   }
  }
  if encoding&&!p.avc{endEncode()}
  encoding=p.avc
  captureStart:=time.Now()
  canPreview=p.scroll
  deferred:=false
  if preview&&p.scroll{
   p.deferred=&deferred
   p.panCredit=p.tiles&&guard.panCredit(&window)
  }
  compact:=bands&&p.atlas&&p.adaptive&&(relay||guard.level>0||frame==0)
  p.screenPNG=compact&&lossless&&(ink||guard.level>0||frame==0)
  if compact&&!preview&&p.width*p.height>=480000&&p.height>=256{p.bands=&bandFrame{fastMasks:masks,vertical:planes&&allowRows,planar:planes,revisit:revisit,lead:ink,ink:ink,sparse:sparse,narrow:narrow,reuse:reuse&&priorBands&&priorPNG==p.screenPNG}}
  if probe!=0{
   p.bands=&bandFrame{fastMasks:masks,vertical:planes&&allowRows,planar:planes,lead:ink,ink:ink,force:true}
  }
  if sparse&&p.bands!=nil&&!mustFinish&&prev!=""&&window.count==0&&p.deferred==nil{
   p.bands.stale=func()bool{
    n.mu.Lock();defer n.mu.Unlock()
    return inputSequence!=capturedSequence
   }
  }
  pendingCheck:=recheck
  recheck=time.Time{}
  img:=grab(p)
  forceDrain=deferred
  if deferred&&guard.enabled{next=deferredCaptureDeadline(next,time.Now(),opts.fps==0)}
  captureElapsed:=time.Since(captureStart)
  maxCapture=max(maxCapture,captureElapsed)
  if img==nil||len(img)>0xffffff{return}
  if len(img)==0{
   // A cursor-only capture must never wait for a subsequent image.
   if arrow!=lastArrow{
    if packet(c,10,arrow[:])!=nil{return}
    lastArrow=arrow
   }
   // A desktop application may repaint just after the click. Check once
   // more within a display interval instead of sleeping a full frame.
   if (interactive||!pendingCheck.IsZero())&&guard.enabled&&opts.fps==0&&p.scroll&&!deferred&&
      guard.repaintWindow(&window,time.Now(),captureElapsed,burst,pendingCheck){
    next,recheck=repaintCheck(next.Add(-period),period,captureElapsed,burst,pendingCheck)
   }
   if !p.fast||p.avc||frame==0{return}
   if post!=nil&&packet(c,5,post)!=nil{return}
   // Empty frames also consume a credit. Keep one-second heartbeats while
   // idle so high-RTT links have room for the next real screen change.
   if p.patch&&post==nil&&time.Since(lastVideo)<time.Second{idle=true;continue}
   if p.scroll&&post==nil{idle=true;continue}
   if packet(c,7,[]byte{0})!=nil{return}
   lastVideo=time.Now()
   window.push(7,1,false,time.Now())
   continue
  }
  kind:=byte(0)
  if p.avc && len(img)>4 && img[0]==0 && img[1]==0{
   kind=4;layout[7]=1
  }
  if p.patch&&!p.avc&&len(img)>6&&img[0]=='P'&&img[1]=='D'{
   kind=8;img=img[2:]
  }
  if p.atlas&&len(img)>6&&img[0]=='P'&&img[1]=='A'{
   kind=9;img=img[2:]
  }
  if p.scroll&&len(img)>=10&&img[0]=='P'&&img[1]=='S'{
   kind=11;img=img[2:]
  }
  batchVisual:=readyVisualPrefix(p,kind,len(img),compact,post)
  if arrow!=lastArrow{
   if batchVisual{
    if !wire.stageVisual(10,arrow[:]){return}
   }else if packet(c,10,arrow[:])!=nil{return}
   lastArrow=arrow
  }
  if atlas{layout[7]|=252}
  if channel!=0{layout[7]|=2}
  if opts.extended && string(layout)!=prev{
   priorBands=false
   if p.bands!=nil{p.bands.reuse=false;p.bands.stale=nil}
   if batchVisual{
    if !wire.stageVisual(3,layout){return}
   }else if packet(c,3,layout)!=nil{return}
   prev=string(layout)
  }
  n.mu.Lock()
  current,bounds=p.display,area
  n.mu.Unlock()
  if post!=nil&&packet(c,5,post)!=nil{return}
  if feedback!=0&&feedback!=sentID{
   if !wire.stage(14,[]byte{byte(feedback>>8),byte(feedback)}){return}
  }
  started:=time.Now()
  size:=len(img)
  oldBands,oldPNG:=priorBands,priorPNG
  carry:=priorBands&&patchBase&&priorPNG==p.screenPNG&&(kind==8||kind==9||kind==11)
  priorBands=p.bands!=nil&&len(p.bands.pixels)>0
  priorPNG=p.screenPNG
  if priorBands{
   var err error
   if probe!=0{
    reply:=[]byte{probe}
    if quickProbe{reply=append(reply,1)}
    if !wire.stage(16,reply){return}
   }
   size,err=transport.bands(c,&wire,p)
   if err!=nil{return}
   if p.bands.aborted{
    priorBands,priorPNG=oldBands,oldPNG
    discardedProgress=true
    mustFinish=true
    next=time.Now()
    continue
   }
   maxCapture=max(maxCapture,captureElapsed+p.bands.encode)
  }else{
   packetKind:=kind
   if compact&&(kind==8||kind==9||kind==11){packetKind,img=transport.pack(kind,img)}
   if wire.send(c,packetKind,img)!=nil{return}
   size=len(img)
  }
  // The receiver also discards the tag when abandoning a frame. Mark it
  // sent only once the corresponding complete image is on the wire.
  sentID=feedback
  mustFinish=false
  if carry{priorBands=true}
  lastVideo=time.Now()
  window.push(kind,size,p.adaptive&&(p.patch||p.avc),started)
  if priorBands&&!carry&&probe==0&&relay&&p.adaptive{
   window.slots[(window.head+window.count-1)%len(window.slots)].banded=true
  }
 }
}
