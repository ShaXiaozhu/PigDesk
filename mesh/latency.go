package mesh

import (
 "bytes"
 "image"
 "time"
)

// Compare whole rows first. Only inspect the changed rows at MCU granularity.
// Align to 16 pixels so JPEG chroma blocks line up with the previous full frame.
func damage(a,b []byte,w,h int)image.Rectangle{
 full:=image.Rect(0,0,w,h)
 if w<=0||h<=0||len(a)!=w*h*4||len(b)!=len(a){return full}
 stride:=4*w
 same:=func(y int)bool{return bytes.Equal(a[y*stride:(y+1)*stride],b[y*stride:(y+1)*stride])}
 top,bottom:=0,h
 for top<h&&same(top){top++}
 if top==h{return image.Rectangle{}}
 for bottom>top&&same(bottom-1){bottom--}
 left,right:=w,0
 for y:=top;y<bottom;y++{
  off:=y*stride
  for x:=0;x<left;x+=16{
   i,j:=off+x*4,off+min(w,x+16)*4
   if !bytes.Equal(a[i:j],b[i:j]){left=x;break}
  }
  for x:=(w-1)&^15;x>=right;x-=16{
   i,j:=off+x*4,off+min(w,x+16)*4
   if !bytes.Equal(a[i:j],b[i:j]){right=min(x+16,w);break}
  }
  if left==0&&right==w{break}
 }
 return image.Rect(left,top&^15,right,min(h,(bottom+15)&^15))
}

// Backpressure is measured at the frame credit gate, not from an ICMP ping.
type pressure struct{ level,slow,good int }
func(q *pressure) observe(wait,period time.Duration){
 if wait>period/2{
  q.good=0;q.slow++
  if q.slow>=3{q.level=min(4,q.level+1);q.slow=0}
 }else if wait<period/6{
  q.slow=0;q.good++
  if q.good>=24{q.level=max(0,q.level-1);q.good=0}
 }else{q.slow=0;q.good=0}
}
func(q pressure) quality(base int)int{return min(base,max(32,base-9*q.level))}
