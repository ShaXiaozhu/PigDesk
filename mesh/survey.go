package mesh

import (
 "context"
 "encoding/binary"
 "net"
 "sort"
 "time"
)

// A survey is only a scheduling hint. The viewer requests it over the
// existing authenticated session and never supplies a URL or address.
// Each host independently restricts traffic to its official HTTPS map.
const surveyLimit=8

func surveyRows(rows []RelayLine,home string)[]RelayLine{
 var out []RelayLine
 for _,l:=range rows{
  if l.ID<1||l.ID>999||l.managed||len(l.endpoints)==0{continue}
  ep:=l.endpoints[0]
  if !publicDERP.MatchString(ep.host){continue}
  out=append(out,RelayLine{ID:l.ID,Code:l.Code,endpoints:[]relayEndpoint{ep}})
 }
 rank:=func(code string)int{
  switch{
  case code==home:return 0
  case nearby(code):return 1
  case code=="tok"||code=="sin"||code=="sel"||code=="osa":return 2
  case code=="sea"||code=="lax"||code=="nyc":return 3
  case asia(code):return 4
  }
  return 5
 }
 sort.SliceStable(out,func(i,j int)bool{return rank(out[i].Code)<rank(out[j].Code)})
 return out[:min(surveyLimit,len(out))]
}

func encodeSurvey(ticket int,rows []RelayLine)[]byte{
 if ticket<=0||ticket>65535{return nil}
 buf:=make([]byte,2,2+4*surveyLimit)
 binary.BigEndian.PutUint16(buf,uint16(ticket))
 for _,l:=range rows{
  if l.ID<=0||l.ID>999||l.MS<1||l.MS>1900{continue}
  buf=binary.BigEndian.AppendUint16(buf,uint16(l.ID))
  buf=binary.BigEndian.AppendUint16(buf,uint16(l.MS))
  if len(buf)==cap(buf){break}
 }
 if len(buf)==2{return nil}
 return buf
}

// Caller holds n.mu after checking that this is an active, allowed
// peer. Rate-limit across reconnects, and never block the input reader.
func(n *Node)offerSurveyLocked(peer net.Conn,ticket int,done <-chan struct{},out chan<- []byte){
 if ticket==0||!n.active||n.server==nil||n.ctx==nil||time.Now().Before(n.nextSurvey)||
    n.inboundPathPeer==peer&&(n.inboundDirect||n.inboundPeerRelay){return}
 n.nextSurvey=time.Now().Add(2*time.Minute)
 home:=n.info.HomeDERP
 server:=n.server
 ctx,cancel:=context.WithTimeout(n.ctx,1800*time.Millisecond)
 go func(){select{case <-done:cancel();case <-ctx.Done():}}()
 go func(){
  defer cancel()
  lc,err:=server.LocalClient()
  if err!=nil{return}
  dm,err:=lc.CurrentDERPMap(ctx)
  if err!=nil||ctx.Err()!=nil{return}
  rows:=surveyRows(relayLines(dm),home)
  budget,stop:=context.WithTimeout(ctx,1450*time.Millisecond)
  scanLines(budget,rows,measureEndpoint,func(){})
  stop()
  data:=encodeSurvey(ticket,rows)
  if len(data)==0||ctx.Err()!=nil{return}
  select{case out<-data:case <-done:default:}
 }()
}

// Bound the response to one small control packet between frames, never
// interleave with the writer while it owns an in-progress image.
func sendSurvey(c net.Conn,out <-chan []byte)error{
 select{case data:=<-out:return packet(c,22,data);default:return nil}
}

func(n *Node)startSurveyLocked(ch chan int){
 if n.lineCmd!=ch||n.info.Route!="Relay"||n.info.PeerRelayed||n.info.ManualLine!=0{return}
 n.surveySeq=n.surveySeq%65535+1
 n.info.RouteSurvey=n.surveySeq
 n.surveyHints=nil
}

func(n *Node)clearSurveyLocked(){
 n.info.RouteSurvey=0
 n.surveyHints=nil
}

// A stale, malformed or duplicated response cannot affect another
// connection, trigger a preference, or count as a measured frame.
func(n *Node)ReportSurvey(data []byte){
 if len(data)<6||len(data)>2+4*surveyLimit||len(data)%4!=2{return}
 ticket:=int(binary.BigEndian.Uint16(data))
 hints:=make(map[int]int,surveyLimit)
 for i:=2;i<len(data);i+=4{
  id,ms:=int(binary.BigEndian.Uint16(data[i:])),int(binary.BigEndian.Uint16(data[i+2:]))
  if id<=0||id>999||ms<1||ms>1900||hints[id]!=0{return}
  hints[id]=ms
 }
 n.mu.Lock();defer n.mu.Unlock()
 if ticket==0||ticket!=n.info.RouteSurvey||n.lineCmd==nil||n.surveyHints!=nil||
    n.info.Route!="Relay"||n.info.PeerRelayed||n.info.ManualLine!=0||n.lineResetPending{return}
 n.surveyHints=hints
}

func(n *Node)takeSurvey(ch chan int)map[int]int{
 n.mu.Lock();defer n.mu.Unlock()
 if n.lineCmd!=ch{return nil}
 hints:=n.surveyHints
 n.clearSurveyLocked()
 return hints
}

// For a shared relay the two warm round trips roughly cover one request
// and one response. They do not include processing or full-frame traffic.
// Require two comparable regions and a clear margin over both observed
// first blocks. Ties favor the smaller worst leg. No extra wait for data.
func twoEndTrial(rows []RelayLine,hints map[int]int,home,peer string,pairHome bool,baseline,first int)int{
 if len(hints)<2||home==""||peer==""||baseline<=50||first*4<baseline*3{return -1}
 best,total,slow,compared:=-1,0,0,0
 for i,l:=range rows{
  remote:=hints[l.ID]
  if l.ID<=0||l.ID>999||l.MS<=0||l.MS>1900||remote<1||remote>1900||l.managed||len(l.endpoints)==0{continue}
  compared++
  if l.Code==home&&!pairHome{continue}
  sum,worst:=l.MS+remote,max(l.MS,remote)
  if sum*5>first*4{continue}
  if best<0||sum<total||sum==total&&worst<slow{best,total,slow=i,sum,worst}
 }
 if compared<2{return -1}
 return best
}
