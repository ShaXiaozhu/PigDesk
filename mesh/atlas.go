package mesh

import(
 "bytes"
 "image"
 "image/jpeg"
)

// Compare exact pixels in MCU-aligned tiles. Pack only when the atlas,
// including padding, takes at most half the area of a normal update.
type tileAtlas struct{
 compact bool
 ink inkWriter
 ids [512]int
 pixels *image.RGBA
}
func(a *tileAtlas)encode(out *bytes.Buffer,now,prior []byte,w,h,q int,region image.Rectangle,normalArea int)bool{
 if normalArea<32768||len(now)!=w*h*4||len(prior)!=len(now){return false}
 const side=32
 cols:=(w+31)/32
 count:=0
 for y:=region.Min.Y&^31;y<region.Max.Y;y+=side{
  for x:=region.Min.X&^31;x<region.Max.X;x+=side{
   end:=min(w,x+side)
   for j:=y;j<min(h,y+side);j++{
    l,r:=(j*w+x)*4,(j*w+end)*4
    if bytes.Equal(now[l:r],prior[l:r]){continue}
    if count>=len(a.ids)||(count+1)*2048>normalArea{return false}
    a.ids[count]=y/side*cols+x/side
    count++
    break
   }
  }
 }
 out.Reset()
 out.WriteString("PA")
 return a.write(out,now,w,h,q,count,normalArea)
}
func(a *tileAtlas)write(out *bytes.Buffer,now []byte,w,h,q,count,normalArea int)bool{
 const side=32
 cols:=(w+31)/32
 if count==0{return false}
 width:=min(count,16)*side
 height:=((count+15)/16)*side
 if width*height*2>normalArea{return false}
 n:=width*height*4
 if a.pixels==nil||cap(a.pixels.Pix)<n{
  a.pixels=image.NewRGBA(image.Rect(0,0,width,height))
 }else{
  a.pixels.Pix=a.pixels.Pix[:n]
  clear(a.pixels.Pix)
  a.pixels.Rect=image.Rect(0,0,width,height)
  a.pixels.Stride=width*4
 }
 out.Write([]byte{byte(count>>8),byte(count)})
 for i,id:=range a.ids[:count]{
  out.Write([]byte{byte(id>>8),byte(id)})
  x,y:=id%cols*side,id/cols*side
  for row:=0;row<min(side,h-y);row++{
   src:=((y+row)*w+x)*4
   dst:=((i/16*side+row)*width+i%16*side)*4
   copy(a.pixels.Pix[dst:],now[src:src+min(side,w-x)*4])
  }
 }
 if a.compact&&count>=4{
  // Padding is never sampled by the receiver. Mark it opaque so partial
  // rows and edge tiles can use the same reversible RGB encoder.
  for i:=3;i<n;i+=4{a.pixels.Pix[i]=255}
  a.ink.dense=true
  exact:=a.ink.encode(a.pixels.Pix,width,height,0)
  if exact!=nil&&len(exact)*16<=width*height{
   out.Write(exact)
   return true
  }
  if exact!=nil{
   start:=out.Len()
   if jpeg.Encode(out,a.pixels,&jpeg.Options{Quality:q})!=nil{return false}
   if len(exact)*10<=(out.Len()-start)*9{out.Truncate(start);out.Write(exact)}
   return true
  }
 }
 return jpeg.Encode(out,a.pixels,&jpeg.Options{Quality:q})==nil
}
