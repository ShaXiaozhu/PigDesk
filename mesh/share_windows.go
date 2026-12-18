package mesh

/*
#cgo LDFLAGS: -lgdi32 -luser32
#include <windows.h>
#include <stdint.h>
static int screen(unsigned char* pixels,int* width,int* height,int edge) {
 int w=GetSystemMetrics(SM_CXSCREEN), h=GetSystemMetrics(SM_CYSCREEN);
 if(w<1 || h<1)return 0;
 int scale=max(edge,max(w,h));
 int sw=w*edge/scale,sh=h*edge/scale;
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
  if(StretchBlt(mem,0,0,sw,sh,screen,0,0,w,h,SRCCOPY|CAPTUREBLT)){
   CURSORINFO ci={0};ci.cbSize=sizeof(ci);
   if(GetCursorInfo(&ci) && (ci.flags&CURSOR_SHOWING))
    DrawIconEx(mem,ci.ptScreenPos.x*sw/w,ci.ptScreenPos.y*sh/h,ci.hCursor,20,20,0,NULL,DI_NORMAL);
   GdiFlush();
   for(int i=0;i<sw*sh;i++){
    unsigned char* src=((unsigned char*)data)+i*4;
    pixels[i*4]=src[2];pixels[i*4+1]=src[1];pixels[i*4+2]=src[0];pixels[i*4+3]=255;
   }
   *width=sw;*height=sh;ok=1;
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
 if(op==6 || op==7){
  e.type=INPUT_KEYBOARD;
  if(op==6){e.ki.wScan=x;e.ki.dwFlags=KEYEVENTF_UNICODE;}
  else { if(x!=8 && x!=9 && x!=13 && x!=27 && !(x>=37 && x<=40) && x!=46)return; e.ki.wVk=x;}
  SendInput(1,&e,sizeof(e));e.ki.dwFlags|=KEYEVENTF_KEYUP;SendInput(1,&e,sizeof(e));return;
 }
 if(op==5){e.mi.dwFlags=MOUSEEVENTF_WHEEL;e.mi.mouseData=(LONG)(short)x;}
 else if(op==9){e.mi.dwFlags=MOUSEEVENTF_LEFTUP;}
 else {
  if(op<1 || op>4)return;
  e.mi.dx=x;e.mi.dy=y;e.mi.dwFlags=MOUSEEVENTF_ABSOLUTE|MOUSEEVENTF_MOVE;
  if(op==2)e.mi.dwFlags|=MOUSEEVENTF_LEFTDOWN;
  if(op==3)e.mi.dwFlags|=MOUSEEVENTF_LEFTUP;
  if(op==4)e.mi.dwFlags|=MOUSEEVENTF_RIGHTDOWN;
 }
 SendInput(1,&e,sizeof(e));
 if(op==4){e.mi.dwFlags=MOUSEEVENTF_RIGHTUP;SendInput(1,&e,sizeof(e));}
}
*/
import "C"
import("bytes";"image";"image/jpeg";"sync")

var cache=sync.Pool{New:func()any{return make([]byte,1920*1920*4)}}
func capture(p profile)[]byte{
 raw:=cache.Get().([]byte);defer cache.Put(raw)
 var w,h C.int
 if C.screen((*C.uchar)(&raw[0]),&w,&h,C.int(p.edge))==0{return nil}
 img:=&image.RGBA{Pix:raw,Stride:int(w)*4,Rect:image.Rect(0,0,int(w),int(h))}
 var out bytes.Buffer
 if jpeg.Encode(&out,img,&jpeg.Options{Quality:p.quality})!=nil{return nil}
 return out.Bytes()
}
func control(op byte,x,y uint16){C.event(C.int(op),C.int(x),C.int(y))}
