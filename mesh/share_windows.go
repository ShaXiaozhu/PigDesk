package mesh

/*
#cgo LDFLAGS: -lgdi32 -luser32
#include <windows.h>
#include <stdint.h>
#ifdef __SSE2__
#include <emmintrin.h>
#endif
typedef struct {RECT r[16];int n;} Monitors;
static BOOL CALLBACK collect(HMONITOR m,HDC dc,LPRECT region,LPARAM arg){
 Monitors* s=(Monitors*)arg;
 MONITORINFO info={0};info.cbSize=sizeof(info);
 if(s->n<16 && GetMonitorInfoW(m,&info)){
  int i=s->n++;
  if((info.dwFlags&MONITORINFOF_PRIMARY)&&i){s->r[i]=s->r[0];i=0;}
  s->r[i]=info.rcMonitor;
 }
 return TRUE;
}
static void getScreens(Monitors* s){EnumDisplayMonitors(NULL,NULL,collect,(LPARAM)s);}
typedef int (__cdecl *EncodeFn)(unsigned char*,int,int,int,unsigned char*,int);
static int encode(unsigned char* p,int w,int h,int fps,unsigned char* out,int cap){
 EncodeFn fn=(EncodeFn)GetProcAddress(GetModuleHandleW(NULL),"PigEncode");
 return fn?fn(p,w,h,fps,out,cap):0;
}
typedef struct {
 HDC mem; HBITMAP bmp; HGDIOBJ old; void* data; int width,height;
} FrameStore;
static void clearStore(FrameStore* f){
 if(f->mem && f->old)SelectObject(f->mem,f->old);
 if(f->bmp)DeleteObject(f->bmp);
 if(f->mem)DeleteDC(f->mem);
 *f=(FrameStore){0};
}
static int prepareStore(FrameStore* f,HDC dc,int w,int h){
 if(f->mem && f->width==w && f->height==h)return 1;
 clearStore(f);
 BITMAPINFO bi={0};
 bi.bmiHeader.biSize=sizeof(BITMAPINFOHEADER);
 bi.bmiHeader.biWidth=w;bi.bmiHeader.biHeight=-h;
 bi.bmiHeader.biPlanes=1;bi.bmiHeader.biBitCount=32;
 f->mem=CreateCompatibleDC(dc);
 f->bmp=CreateDIBSection(dc,&bi,DIB_RGB_COLORS,&f->data,NULL,0);
 if(f->mem && f->bmp && f->data){
  f->old=SelectObject(f->mem,f->bmp);
  if(f->old && f->old!=HGDI_ERROR){
   f->width=w;f->height=h;SetStretchBltMode(f->mem,COLORONCOLOR);return 1;
  }
 }
 clearStore(f);return 0;
}
static void rgbaCopy(unsigned char* pixels,const unsigned char* src,int n){
 int i=0;
#ifdef __SSE2__
 const __m128i rb=_mm_set1_epi32(255),green=_mm_set1_epi32(0xff00),alpha=_mm_set1_epi32(0xff000000);
 for(;i+4<=n;i+=4){
  __m128i v=_mm_loadu_si128((const __m128i*)(src+i*4));
  __m128i r=_mm_and_si128(_mm_srli_epi32(v,16),rb);
  __m128i b=_mm_slli_epi32(_mm_and_si128(v,rb),16);
  _mm_storeu_si128((__m128i*)(pixels+i*4),_mm_or_si128(_mm_or_si128(r,b),_mm_or_si128(alpha,_mm_and_si128(v,green))));
 }
#endif
 for(;i<n;i++){
  pixels[i*4]=src[i*4+2];pixels[i*4+1]=src[i*4+1];pixels[i*4+2]=src[i*4];pixels[i*4+3]=255;
 }
}
static void currentArrow(int left,int top,int w,int h,unsigned char* arrow){
 CURSORINFO ci={0};ci.cbSize=sizeof(ci);
 if(!GetCursorInfo(&ci)||!(ci.flags&CURSOR_SHOWING)||ci.hCursor!=LoadCursorW(NULL,MAKEINTRESOURCEW(32512)))return;
 int x=ci.ptScreenPos.x-left,y=ci.ptScreenPos.y-top;
 if(x<0||x>=w||y<0||y>=h)return;
 unsigned int u=(unsigned int)((int64_t)x*65535/(w>1?w-1:1));
 unsigned int v=(unsigned int)((int64_t)y*65535/(h>1?h-1:1));
 arrow[0]=1;arrow[1]=u>>8;arrow[2]=u;arrow[3]=v>>8;arrow[4]=v;
}
static int screen(FrameStore* f,unsigned char* pixels,int left,int top,int w,int h,int sw,int sh,int hide,unsigned char* arrow) {
 if(w<1||h<1||sw<1||sh<1)return 0;
 HDC dc=GetDC(NULL);
 if(!dc)return 0;
 int ok=0;
 if(prepareStore(f,dc,sw,sh)){
  BOOL copied=(sw==w && sh==h)?BitBlt(f->mem,0,0,w,h,dc,left,top,SRCCOPY|CAPTUREBLT):
       StretchBlt(f->mem,0,0,sw,sh,dc,left,top,w,h,SRCCOPY|CAPTUREBLT);
  if(copied){
   CURSORINFO ci={0};ci.cbSize=sizeof(ci);
   if(!hide && GetCursorInfo(&ci) && (ci.flags&CURSOR_SHOWING)){
    int x=ci.ptScreenPos.x-left,y=ci.ptScreenPos.y-top;
    if(arrow && ci.hCursor==LoadCursorW(NULL,MAKEINTRESOURCEW(32512))){
     if(x>=0 && x<w && y>=0 && y<h){
      unsigned int u=(unsigned int)((int64_t)x*65535/(w>1?w-1:1));
      unsigned int v=(unsigned int)((int64_t)y*65535/(h>1?h-1:1));
      arrow[0]=1;arrow[1]=u>>8;arrow[2]=u;arrow[3]=v>>8;arrow[4]=v;
     }
    }else{
     DrawIconEx(f->mem,x*sw/w,y*sh/h,ci.hCursor,20,20,0,NULL,DI_NORMAL);
    }
   }
   GdiFlush();
   rgbaCopy(pixels,(const unsigned char*)f->data,sw*sh);
   ok=1;
  }
 }
 ReleaseDC(NULL,dc);
 if(!ok)clearStore(f);
 return ok;
}
static void event(int op,int x,int y){
 INPUT e={0};
 if(op==13){
  if(x!=65 && x!=67 && x!=86 && x!=88 && x!=90 && x!=89 && x!=83 && x!=9)return;
  INPUT a[4]={0};for(int i=0;i<4;i++)a[i].type=INPUT_KEYBOARD;
  a[0].ki.wVk=a[3].ki.wVk=x==9?VK_MENU:VK_CONTROL;
  a[1].ki.wVk=a[2].ki.wVk=x;
  a[2].ki.dwFlags=a[3].ki.dwFlags=KEYEVENTF_KEYUP;
  SendInput(4,a,sizeof(INPUT));return;
 }
 if(op==6 || op==7){
  e.type=INPUT_KEYBOARD;
  if(op==6){e.ki.wScan=x;e.ki.dwFlags=KEYEVENTF_UNICODE;}
  else { if(x!=8 && x!=9 && x!=13 && x!=27 && !(x>=37 && x<=40) && x!=46 && !(x>=33 && x<=36) && !(x>=112 && x<=123))return; e.ki.wVk=x;}
  SendInput(1,&e,sizeof(e));e.ki.dwFlags|=KEYEVENTF_KEYUP;SendInput(1,&e,sizeof(e));return;
 }
 if(op==5){e.mi.dwFlags=MOUSEEVENTF_WHEEL;e.mi.mouseData=(LONG)(short)x;}
 else if(op==9){e.mi.dwFlags=MOUSEEVENTF_LEFTUP;}
 else {
  if(op<1 || op>4)return;
  e.mi.dx=x;e.mi.dy=y;e.mi.dwFlags=MOUSEEVENTF_VIRTUALDESK|MOUSEEVENTF_ABSOLUTE|MOUSEEVENTF_MOVE;
  if(op==2)e.mi.dwFlags|=MOUSEEVENTF_LEFTDOWN;
  if(op==3)e.mi.dwFlags|=MOUSEEVENTF_LEFTUP;
  if(op==4)e.mi.dwFlags|=MOUSEEVENTF_RIGHTDOWN;
 }
 SendInput(1,&e,sizeof(e));
 if(op==4){e.mi.dwFlags=MOUSEEVENTF_RIGHTUP;SendInput(1,&e,sizeof(e));}
}
static int focusedEdit(int x,int y){
 typedef int (__cdecl *FocusFn)(int,int);
 FocusFn fn=(FocusFn)GetProcAddress(GetModuleHandleW(NULL),"PigTextFocus");
 return fn?fn(x,y):0;
}
*/
import "C"
import("bytes";"image";"image/jpeg")

func init(){
 readLiveArrow=func(d display)(a [5]byte){
  C.currentArrow(C.int(d.x),C.int(d.y),C.int(d.w),C.int(d.h),(*C.uchar)(&a[0]))
  return
 }
 editableAt=func(x,y uint16)byte{return byte(C.focusedEdit(C.int(x),C.int(y)))}
}
func textFocused()bool{return C.focusedEdit(-1,-1)==3}
func screens()([]display,display){
 var m C.Monitors
 C.getScreens(&m)
 var list []display
 for i:=0;i<int(m.n);i++{
  r:=m.r[i];list=append(list,display{int(r.left),int(r.top),int(r.right-r.left),int(r.bottom-r.top)})
 }
 return list,display{int(C.GetSystemMetrics(76)),int(C.GetSystemMetrics(77)),int(C.GetSystemMetrics(78)),int(C.GetSystemMetrics(79))}
}
func endEncode(){C.encode(nil,0,0,0,nil,0)}
// Buffers belong to one verified session. The writer finishes before the next capture.
type captureState struct{
 lossless screenPNG
 atlas tileAtlas
 surface C.FrameStore
 current,previous,encoded []byte
 dirty uint16
 patches int
 last video
 jpeg bytes.Buffer
}
func resize(b []byte,n int)[]byte{
 if cap(b)<n{return make([]byte,n)}
 return b[:n]
}
func(f *captureState)releaseSurface(){C.clearStore(&f.surface)}
func(f *captureState)capture(p video)[]byte{
 if p.deferred==nil{
  if p.bands!=nil&&p.bands.stale!=nil{
   prev,last,count,dirty:=f.previous,f.last,f.patches,f.dirty
   p.bands.rollback=func(){
    f.current,f.previous=f.previous,prev
    f.last,f.patches,f.dirty=last,count,dirty
   }
  }
  return f.encodeFrame(p)
 }
 // A deferred frame must not advance the reference for later patches.
 // Only the scratch buffer is written. The prior raw pixels stay intact.
 prev,last,count,dirty:=f.previous,f.last,f.patches,f.dirty
 deferred:=p.deferred
 p.deferred=nil
 // A preview may commit only a small delta. If the damage requires a
 // full image, stop after capture rather than encoding a throwaway JPEG.
 var probe bandFrame
 p.bands=&probe
 data:=f.encodeFrame(p)
 if len(data)==0||len(probe.pixels)==0&&p.fitsPreview(data){return data}
 f.current,f.previous=f.previous,prev
 f.last,f.patches,f.dirty=last,count,dirty
 *deferred=true
 return []byte{}
}
func(f *captureState)encodeFrame(p video)[]byte{
 size:=p.width*p.height*4
 f.current=resize(f.current,size)
 raw:=f.current
 var hide C.int
 if p.hide{hide=1}
 var arrow *C.uchar
 if p.cursor!=nil{*p.cursor=[5]byte{};arrow=(*C.uchar)(&p.cursor[0])}
 if C.screen(&f.surface,(*C.uchar)(&raw[0]),C.int(p.x),C.int(p.y),C.int(p.w),C.int(p.h),C.int(p.width),C.int(p.height),hide,arrow)==0{return nil}
 full:=image.Rect(0,0,p.width,p.height)
 rect:=full
 if p.fast&&!p.avc{
  // Negotiating new packet types changes neither the raw pixels nor
  // the reference size. Compare the actual captures across that change.
  key:=p
  f.atlas.compact=p.tiles
  key.panCredit=false;key.tiles=false;key.screenPNG=false;key.bands=nil;key.cursor=nil;key.atlas=false;key.scroll=false;key.adaptive=false
  if key==f.last&&(p.bands==nil||!p.bands.force){
   if p.bands!=nil&&p.bands.reuse&&f.patches<120{
    p.bands.prior=f.previous
    p.bands.dirty=f.dirty
   }
   if p.patch{
    region:=damage(raw,f.previous,p.width,p.height)
    if region.Empty(){return []byte{}}
    if f.patches<120{
     if region.Dx()*region.Dy()*5<p.width*p.height*3{rect=region}
     area:=rect.Dx()*rect.Dy()
     if p.scroll&&f.atlas.scroll(&f.jpeg,raw,f.previous,p.width,p.height,p.quality,region,area)||
        p.atlas&&f.atlas.encode(&f.jpeg,raw,f.previous,p.width,p.height,p.quality,region,rect.Dx()*rect.Dy()){
      // Atlas and scroll destinations are rounded to 32-pixel tiles.
      f.dirty|=touchedBands(p.height,region.Min.Y&^31,min(p.height,(region.Max.Y+31)&^31))
      f.previous,f.current=raw,f.previous
      f.patches++
      return f.jpeg.Bytes()
     }
    }
   }else if bytes.Equal(raw,f.previous){return []byte{}}
  }
  f.previous,f.current=raw,f.previous
  f.last=key
 }else{f.last=video{}}
 if p.avc{
  f.encoded=resize(f.encoded,min(0xffffff,size+65536))
  buf:=f.encoded
  n:=int(C.encode((*C.uchar)(&raw[0]),C.int(p.width),C.int(p.height),C.int(p.fps),(*C.uchar)(&buf[0]),C.int(len(buf))))
  if n>0&&n<=len(buf){return buf[:n]}
 }
 if p.bands!=nil&&rect==full{
  f.patches=0;f.dirty=0
  p.bands.pixels=raw
  return []byte{'P','B'}
 }
 img:=&image.RGBA{Pix:raw,Stride:p.width*4,Rect:image.Rect(0,0,p.width,p.height)}
 f.jpeg.Reset()
 if rect!=full{
  f.dirty|=touchedBands(p.height,rect.Min.Y,rect.Max.Y)
  f.patches++
  f.jpeg.Write([]byte{'P','D',byte(rect.Min.X>>8),byte(rect.Min.X),byte(rect.Min.Y>>8),byte(rect.Min.Y)})
  img=img.SubImage(rect).(*image.RGBA)
 }else{f.patches=0;f.dirty=0}
 if jpeg.Encode(&f.jpeg,img,&jpeg.Options{Quality:p.quality})!=nil{return nil}
 if p.screenPNG&&rect!=full{
  if data:=f.lossless.smaller(img,f.jpeg.Bytes()[:6],f.jpeg.Len());data!=nil{return data}
 }
 return f.jpeg.Bytes()
}
func control(op byte,x,y uint16){C.event(C.int(op),C.int(x),C.int(y))}
