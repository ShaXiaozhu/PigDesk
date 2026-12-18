package mesh

import (
 "bytes"
 "image"
)

// Estimate a vertical translation from a bounded number of textured row
// samples. A sampled match is never sufficient to copy any pixels.
func scrollOffset(now,prior []byte,w,h int,r image.Rectangle)int{
 var votes [1025]uint8
 best,score,tries:=0,0,0
 for y:=r.Min.Y+7;y<r.Max.Y;y+=max(7,r.Dy()/43){
  for x:=r.Min.X;x+32<=r.Max.X;x+=max(32,r.Dx()/19){
   i:=(y*w+x)*4
   row:=now[i:i+128]
   if bytes.Equal(row,prior[i:i+128])||bytes.Equal(row[:124],row[4:]){continue}
   tries++
   for d:=1;d<=min(512,h/2);d++{
    hit:=0
    for _,dy:=range [2]int{d,-d}{
     if y+dy<0||y+dy>=h{continue}
     j:=i+dy*w*4
     if bytes.Equal(row,prior[j:j+128]){hit=dy;break}
    }
    if hit!=0{
     votes[512+hit]++
     if n:=int(votes[512+hit]);n>score{best,score=hit,n}
     break
    }
   }
   if score>=6||tries>=48{if score>=3{return best};return 0}
   break
  }
 }
 if score>=3{return best}
 return 0
}

// PS: signed source offset, number of horizontal runs, sorted (tile ID,
// length) pairs, then an optional ordinary atlas of newly exposed pixels.
// Read every copy from the same prior image even when rectangles overlap.
func(a *tileAtlas)scroll(out *bytes.Buffer,now,prior []byte,w,h,q int,r image.Rectangle,area int)bool{
 if r.Dy()<160||r.Dx()<128||len(now)!=w*h*4||len(prior)!=len(now){return false}
 dy:=scrollOffset(now,prior,w,h,r)
 if dy==0{return false}
 out.Reset()
 out.Write([]byte{'P','S',byte(dy>>8),byte(dy),0,0})
 cols:=(w+31)/32
 runs,moved,count:=0,0,0
 for y:=r.Min.Y&^31;y<r.Max.Y;y+=32{
  length:=0
  for x:=r.Min.X&^31;x<r.Max.X;x+=32{
   id:=y/32*cols+x/32
   same,match:=true,y+dy>=0&&min(y+32,h)+dy<=h
   for j:=y;j<min(y+32,h)&&(same||match);j++{
    i,end:=(j*w+x)*4,(j*w+min(x+32,w))*4
    same=same&&bytes.Equal(now[i:end],prior[i:end])
    match=match&&bytes.Equal(now[i:end],prior[i+dy*w*4:end+dy*w*4])
   }
   if !same&&match{
    if length==0{
     if runs>=512{return false}
     runs++
     out.Write([]byte{byte(id>>8),byte(id),0,0})
    }
    length++;moved++
    b:=out.Bytes()
    b[len(b)-1]=byte(length)
    continue
   }
   length=0
   if same{continue}
   if count>=len(a.ids){return false}
   a.ids[count]=id;count++
  }
 }
 if moved<8||moved<count{return false}
 out.Bytes()[4],out.Bytes()[5]=byte(runs>>8),byte(runs)
 return count==0||a.write(out,now,w,h,q,count,area)
}
