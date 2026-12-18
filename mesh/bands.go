package mesh

import (
 "bytes"
 "compress/zlib"
 "encoding/binary"
 "image"
 "image/jpeg"
 "net"
 "time"
 "runtime"
)

// The raw surface stays owned by captureState until the synchronous writer
// finishes. Every band starts on a JPEG MCU boundary. One ACK per image.
type bandFrame struct{ pixels []byte; encode time.Duration }
type relayWriter struct{
 spare *relayWriter
 lossless screenPNG
 jpeg,packed bytes.Buffer
 compressor *zlib.Writer
}

func(r *relayWriter)pack(kind byte,data []byte)(byte,[]byte){
 if len(data)<3072||len(data)>2097152{return kind,data}
 r.packed.Reset()
 var header [4]byte
 binary.BigEndian.PutUint32(header[:],uint32(len(data)))
 header[0]=kind
 r.packed.Write(header[:])
 if r.compressor==nil{
  r.compressor,_=zlib.NewWriterLevel(&r.packed,zlib.BestSpeed)
 }else{r.compressor.Reset(&r.packed)}
 if _,err:=r.compressor.Write(data);err!=nil{return kind,data}
 if err:=r.compressor.Close();err!=nil||r.packed.Len()*100>len(data)*94{return kind,data}
 return 13,r.packed.Bytes()
}

func(r *relayWriter)bands(c net.Conn,wire *videoWriter,p video)(int,error){
 img:=&image.RGBA{Pix:p.bands.pixels,Stride:p.width*4,Rect:image.Rect(0,0,p.width,p.height)}
 // Bound decoder work on tall displays. Avoid a one-row final image.
 rows:=max(96,((p.height+127)/128)*16)
 // Prepare at most one additional strip while Write is blocked. Only
 // this goroutine touches the connection. Always join before returning
 // ownership of the GDI capture surface, even when Write fails.
 if r.spare==nil{r.spare=&relayWriter{}}
 current,next:=r,r.spare
 band:=current.encodeBand(img,p,0,rows)
 total:=0
 ready:=make(chan encodedBand,1)
 for {
  p.bands.encode+=band.elapsed
  if band.err!=nil{return total,band.err}
  more:=band.end<p.height
  if more{
   go func(w *relayWriter,y int){ready<-w.encodeBand(img,p,y,rows)}(next,band.end)
  }
  if err:=wire.send(c,band.kind,band.data);err!=nil{
   if more{<-ready}
   return total,err
  }
  total+=len(band.data)+4
  if !more{return total,nil}
  band=<-ready
  current,next=next,current
 }
}

type encodedBand struct{
 end int
 kind byte
 data []byte
 elapsed time.Duration
 err error
}

func(r *relayWriter)encodeBand(img *image.RGBA,p video,y,rows int)encodedBand{
  end:=min(p.height,y+rows)
  if p.height-end<16{end=p.height}
  start:=time.Now()
  r.jpeg.Reset()
  r.jpeg.Write([]byte{byte(y>>8),byte(y)})
  strip:=img.SubImage(image.Rect(0,y,p.width,end)).(*image.RGBA)
  // Race two read-only encoders, never two frames. The candidate must
  // finish before the capture buffer can be reused, including on error.
  var candidate chan []byte
  if p.screenPNG&&runtime.GOMAXPROCS(0)>1&&flatScreen(strip){
   candidate=make(chan []byte,1)
   go func(y int){
    candidate<-r.lossless.smaller(strip,[]byte{byte(y>>8),byte(y)},2097152)
   }(y)
  }
  err:=jpeg.Encode(&r.jpeg,strip,&jpeg.Options{Quality:p.quality})
  if err!=nil{
   if candidate!=nil{<-candidate}
   return encodedBand{err:err}
  }
  kind,data:=r.pack(12,r.jpeg.Bytes())
  var better []byte
  if candidate!=nil{
   better=<-candidate
   // In parallel mode only the JPEG worker knows the final packed size.
   // Retry the original RGB path if palette overhead would displace a
   // previously lossless band.
   if r.lossless.indexed&&len(better)*100>len(data)*94{
    better=r.lossless.originalPNG(strip,r.jpeg.Bytes()[:2],len(data))
   }
  }else if p.screenPNG&&runtime.GOMAXPROCS(0)==1{
   better=r.lossless.smaller(strip,r.jpeg.Bytes()[:2],len(data))
  }
  if better!=nil&&len(better)*100<=len(data)*94{
   kind,data=12,better
  }
  return encodedBand{end:end,kind:kind,data:data,elapsed:time.Since(start)}
}
