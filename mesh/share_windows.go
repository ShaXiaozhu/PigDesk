package mesh

/*
#cgo LDFLAGS: -lgdi32 -luser32
#include <windows.h>
#include <stdint.h>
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
static int screen(unsigned char* pixels,int left,int top,int w,int h,int sw,int sh,int hide) {
 if(w<1||h<1||sw<1||sh<1)return 0;
 HDC screen=GetDC(NULL);
 if(!screen)return 0;
 HDC mem=CreateCompatibleDC(screen);
 BITMAPINFO bi={0};
 bi.bmiHeader.biSize=sizeof(BITMAPINFOHEADER);
 bi.bmiHeader.biWidth=sw;bi.bmiHeader.biHeight=-sh;
 bi.bmiHeader.biPlanes=1;bi.bmiHeader.biBitCount=32;
 void* data=NULL;
 HBITMAP bmp=CreateDIBSection(screen,&bi,DIB_RGB_COLORS,&data,NULL,0);
 int ok=0;
 if(mem && bmp && data){
  HGDIOBJ old=SelectObject(mem,bmp);
  SetStretchBltMode(mem,COLORONCOLOR);
  if(StretchBlt(mem,0,0,sw,sh,screen,left,top,w,h,SRCCOPY|CAPTUREBLT)){
   CURSORINFO ci={0};ci.cbSize=sizeof(ci);
   if(!hide && GetCursorInfo(&ci) && (ci.flags&CURSOR_SHOWING))
    DrawIconEx(mem,(ci.ptScreenPos.x-left)*sw/w,(ci.ptScreenPos.y-top)*sh/h,ci.hCursor,20,20,0,NULL,DI_NORMAL);
   GdiFlush();
   for(int i=0;i<sw*sh;i++){
    unsigned char* src=((unsigned char*)data)+i*4;
    pixels[i*4]=src[2];pixels[i*4+1]=src[1];pixels[i*4+2]=src[0];pixels[i*4+3]=255;
   }
   ok=1;
  }
  SelectObject(mem,old);
 }
 if(bmp)DeleteObject(bmp);
 if(mem)DeleteDC(mem);
 ReleaseDC(NULL,screen);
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
static int focusedEdit(void){
 typedef int (__cdecl *FocusFn)(void);
 FocusFn fn=(FocusFn)GetProcAddress(GetModuleHandleW(NULL),"PigTextFocus");
 return fn?fn():0;
}
*/
import "C"
import("bytes";"image";"image/jpeg")

func textFocused()bool{return C.focusedEdit()!=0}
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
 current,previous,encoded []byte
 patches int
 last video
 jpeg bytes.Buffer
}
func resize(b []byte,n int)[]byte{
 if cap(b)<n{return make([]byte,n)}
 return b[:n]
}
func(f *captureState)capture(p video)[]byte{
 size:=p.width*p.height*4
 f.current=resize(f.current,size)
 raw:=f.current
 var hide C.int
 if p.hide{hide=1}
 if C.screen((*C.uchar)(&raw[0]),C.int(p.x),C.int(p.y),C.int(p.w),C.int(p.h),C.int(p.width),C.int(p.height),hide)==0{return nil}
 full:=image.Rect(0,0,p.width,p.height)
 rect:=full
 if p.fast&&!p.avc{
  if p==f.last{
   if p.patch{
    region:=damage(raw,f.previous,p.width,p.height)
    if region.Empty(){return []byte{}}
    if f.patches<120&&region.Dx()*region.Dy()*5<p.width*p.height*3{rect=region}
   }else if bytes.Equal(raw,f.previous){return []byte{}}
  }
  f.previous,f.current=raw,f.previous
  f.last=p
 }else{f.last=video{}}
 if p.avc{
  f.encoded=resize(f.encoded,min(0xffffff,size+65536))
  buf:=f.encoded
  n:=int(C.encode((*C.uchar)(&raw[0]),C.int(p.width),C.int(p.height),C.int(p.fps),(*C.uchar)(&buf[0]),C.int(len(buf))))
  if n>0&&n<=len(buf){return buf[:n]}
 }
 img:=&image.RGBA{Pix:raw,Stride:p.width*4,Rect:image.Rect(0,0,p.width,p.height)}
 f.jpeg.Reset()
 if rect!=full{
  f.patches++
  f.jpeg.Write([]byte{'P','D',byte(rect.Min.X>>8),byte(rect.Min.X),byte(rect.Min.Y>>8),byte(rect.Min.Y)})
  img=img.SubImage(rect).(*image.RGBA)
 }else{f.patches=0}
 if jpeg.Encode(&f.jpeg,img,&jpeg.Options{Quality:p.quality})!=nil{return nil}
 return f.jpeg.Bytes()
}
func control(op byte,x,y uint16){C.event(C.int(op),C.int(x),C.int(y))}
