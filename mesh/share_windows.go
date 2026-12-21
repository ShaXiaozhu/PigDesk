package mesh

/*
#cgo LDFLAGS: -lgdi32 -luser32 -ld3d11 -ldxgi -ldxguid
#define COBJMACROS
#include <windows.h>
#include <stdint.h>
#include <stdlib.h>
#include <d3d11.h>
#include <dxgi1_2.h>
#if defined(__has_include)
#if __has_include(<dxgi1_6.h>)
#include <dxgi1_6.h>
#endif
#endif
#ifdef __SSE2__
#include <emmintrin.h>
#endif
#if defined(__GNUC__) && !defined(__clang__) && (defined(__x86_64__) || defined(__i386__))
#include <immintrin.h>
#define PIG_SIMD_DISPATCH 1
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
static void rgbaCopyBase(unsigned char* pixels,const unsigned char* src,int n){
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
// The conversion is pixel-exact, including the opaque alpha byte. Resolve
// the CPU path at runtime: neither the build runner nor every client has
// AVX2, and the original scalar/SSE2 loop remains available on older CPUs.
typedef void (*RGBAFn)(unsigned char*,const unsigned char*,int);
#ifdef PIG_SIMD_DISPATCH
__attribute__((target("ssse3")))
static void rgbaCopySSSE3(unsigned char* pixels,const unsigned char* src,int n){
 const __m128i shuffle=_mm_setr_epi8(2,1,0,3,6,5,4,7,10,9,8,11,14,13,12,15),alpha=_mm_set1_epi32(0xff000000);
 int i=0;
 for(;i+4<=n;i+=4){
  __m128i v=_mm_loadu_si128((const __m128i*)(src+i*4));
  _mm_storeu_si128((__m128i*)(pixels+i*4),_mm_or_si128(_mm_shuffle_epi8(v,shuffle),alpha));
 }
 if(i<n)rgbaCopyBase(pixels+i*4,src+i*4,n-i);
}
__attribute__((target("avx2")))
static void rgbaCopyAVX2(unsigned char* pixels,const unsigned char* src,int n){
 const __m256i shuffle=_mm256_setr_epi8(2,1,0,3,6,5,4,7,10,9,8,11,14,13,12,15,2,1,0,3,6,5,4,7,10,9,8,11,14,13,12,15),alpha=_mm256_set1_epi32(0xff000000);
 int i=0;
 for(;i+8<=n;i+=8){
  __m256i v=_mm256_loadu_si256((const __m256i*)(src+i*4));
  _mm256_storeu_si256((__m256i*)(pixels+i*4),_mm256_or_si256(_mm256_shuffle_epi8(v,shuffle),alpha));
 }
 _mm256_zeroupper();
 if(i<n)rgbaCopyBase(pixels+i*4,src+i*4,n-i);
}
#endif
static int rgbaMethod(void){
#ifdef PIG_SIMD_DISPATCH
 if(__builtin_cpu_supports("avx2"))return 2;
 if(__builtin_cpu_supports("ssse3"))return 1;
#endif
 return 0;
}
static RGBAFn rgbaCopier(void){
#ifdef PIG_SIMD_DISPATCH
 switch(rgbaMethod()){
  case 2:return rgbaCopyAVX2;
  case 1:return rgbaCopySSSE3;
 }
#endif
 return rgbaCopyBase;
}
static void rgbaCopy(unsigned char* pixels,const unsigned char* src,int n){
 rgbaCopier()(pixels,src,n);
}
static int rgbaRowsWith(unsigned char* pixels,const unsigned char* src,int w,int h,UINT pitch,RGBAFn copy){
 if(!pixels||!src||w<1||h<1||pitch<(UINT)w*4)return 0;
 if(pitch==(UINT)w*4)copy(pixels,src,w*h);
 else for(int y=0;y<h;y++)copy(pixels+(size_t)y*w*4,src+(size_t)y*pitch,w);
 return 1;
}
static int rgbaRows(unsigned char* pixels,const unsigned char* src,int w,int h,UINT pitch){
 return rgbaRowsWith(pixels,src,w,h,pitch,rgbaCopier());
}
static int rgbaRowsBase(unsigned char* pixels,const unsigned char* src,int w,int h,UINT pitch){
 return rgbaRowsWith(pixels,src,w,h,pitch,rgbaCopyBase);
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
// Desktop Duplication uses the compositor's already-presented texture instead
// of waiting for a new desktop BitBlt. Only the exact native, unrotated
// BGRA surface is accepted; GDI remains the authoritative fallback.
typedef struct {
 ID3D11Device* dev;
 ID3D11DeviceContext* ctx;
 IDXGIOutputDuplication* dup;
 ID3D11Texture2D* stage;
 int x,y,w,h,hasPointer,pointerKnown,pending,ownsFrame,inSystemMemory;
 uint32_t attempts,timeouts,noPresent,pointerRejected,readbacks,gpuBusy;
 uint32_t pointerUnknown,pointerBaked,cursorUnavailable,cursorOutside,shapeRejected,protectedRejected,systemMaps,systemMapFailures;
 int64_t diagnosticLastPresent;
 int diagnosticLastTransfer;
 LARGE_INTEGER clock;
} DupStore;
static HRESULT releaseDupFrame(DupStore* f){
 if(!f->ownsFrame)return S_OK;
 f->ownsFrame=0;
 return IDXGIOutputDuplication_ReleaseFrame(f->dup);
}
static void closeDup(DupStore* f){
 if(!f)return;
 releaseDupFrame(f);
 if(f->stage)ID3D11Texture2D_Release(f->stage);
 if(f->dup)IDXGIOutputDuplication_Release(f->dup);
 if(f->ctx)ID3D11DeviceContext_Release(f->ctx);
 if(f->dev)ID3D11Device_Release(f->dev);
 free(f);
}
// Duplication's default BGRA conversion of HDR or wide-gamut outputs need
// not match GDI. Only ordinary SDR outputs are eligible. Older SDK/OS
// combinations without the output description stay on GDI.
static int standardColor(IDXGIOutput* output){
#ifdef __IDXGIOutput6_INTERFACE_DEFINED__
 IDXGIOutput6* ext=NULL;DXGI_OUTPUT_DESC1 d={0};
 if(FAILED(IDXGIOutput_QueryInterface(output,&IID_IDXGIOutput6,(void**)&ext)))return 0;
 int ok=SUCCEEDED(IDXGIOutput6_GetDesc1(ext,&d))&&d.ColorSpace==DXGI_COLOR_SPACE_RGB_FULL_G22_NONE_P709;
 IDXGIOutput6_Release(ext);return ok;
#else
 (void)output;return 0;
#endif
}
static DupStore* openDup(int x,int y,int w,int h){
 if(w<2||h<2||w>3840||h>3840||(int64_t)w*h>8294400)return NULL;
 IDXGIFactory1* factory=NULL;
 IDXGIAdapter1* adapter=NULL;
 IDXGIOutput* output=NULL;
 IDXGIOutput1* ext=NULL;
 DupStore* f=(DupStore*)calloc(1,sizeof(DupStore));
 int ok=0;
 if(!f)return NULL;
 if(FAILED(CreateDXGIFactory1(&IID_IDXGIFactory1,(void**)&factory)))goto done;
 for(UINT i=0;IDXGIFactory1_EnumAdapters1(factory,i,&adapter)==S_OK;i++){
  // Do not substitute WARP/software devices for a hardware capture path.
  DXGI_ADAPTER_DESC1 ad={0};
  if(SUCCEEDED(IDXGIAdapter1_GetDesc1(adapter,&ad))&&!(ad.Flags&DXGI_ADAPTER_FLAG_SOFTWARE)){
   for(UINT j=0;IDXGIAdapter1_EnumOutputs(adapter,j,&output)==S_OK;j++){
    DXGI_OUTPUT_DESC od={0};
    if(SUCCEEDED(IDXGIOutput_GetDesc(output,&od))&&od.AttachedToDesktop&&od.Rotation==DXGI_MODE_ROTATION_IDENTITY&&
       od.DesktopCoordinates.left==x&&od.DesktopCoordinates.top==y&&od.DesktopCoordinates.right==x+w&&od.DesktopCoordinates.bottom==y+h){
     if(!standardColor(output)||FAILED(IDXGIOutput_QueryInterface(output,&IID_IDXGIOutput1,(void**)&ext)))goto done;
     if(FAILED(D3D11CreateDevice((IDXGIAdapter*)adapter,D3D_DRIVER_TYPE_UNKNOWN,NULL,D3D11_CREATE_DEVICE_BGRA_SUPPORT,
       NULL,0,D3D11_SDK_VERSION,&f->dev,NULL,&f->ctx)))goto done;
     if(FAILED(IDXGIOutput1_DuplicateOutput(ext,(IUnknown*)f->dev,&f->dup)))goto done;
     DXGI_OUTDUPL_DESC d={0};IDXGIOutputDuplication_GetDesc(f->dup,&d);
     if(d.Rotation!=DXGI_MODE_ROTATION_IDENTITY||d.ModeDesc.Width!=(UINT)w||d.ModeDesc.Height!=(UINT)h||d.ModeDesc.Format!=DXGI_FORMAT_B8G8R8A8_UNORM)goto done;
     f->inSystemMemory=d.DesktopImageInSystemMemory!=0;
     D3D11_TEXTURE2D_DESC desc={0};desc.Width=w;desc.Height=h;desc.MipLevels=1;desc.ArraySize=1;
     desc.Format=DXGI_FORMAT_B8G8R8A8_UNORM;desc.SampleDesc.Count=1;
     desc.Usage=D3D11_USAGE_STAGING;desc.CPUAccessFlags=D3D11_CPU_ACCESS_READ;
     if(FAILED(ID3D11Device_CreateTexture2D(f->dev,&desc,NULL,&f->stage)))goto done;
     f->x=x;f->y=y;f->w=w;f->h=h;QueryPerformanceFrequency(&f->clock);
     ok=1;goto done;
    }
    IDXGIOutput_Release(output);output=NULL;
   }
  }
  IDXGIAdapter1_Release(adapter);adapter=NULL;
 }
 done:
 if(ext)IDXGIOutput1_Release(ext);
 if(output)IDXGIOutput_Release(output);
 if(adapter)IDXGIAdapter1_Release(adapter);
 if(factory)IDXGIFactory1_Release(factory);
 if(ok)return f;
 closeDup(f);return NULL;
}
// Return one fresh, independently valid texture; do not wait for the
// compositor, use an old staging buffer, or queue another copy while the
// previous GPU transfer is pending. -1 resets duplication; -2 backs off
// a busy GPU temporarily while ordinary GDI capture continues. -3 marks
// an unusable acquired frame (pointer, color or row validation); 0 means
// no new desktop presentation, which is not an admission failure.
static int dupScreen(DupStore* f,unsigned char* pixels,int hide,unsigned char* arrow,int diagnosticForceStaging,int64_t diagnosticPresentAfter){
 if(!f)return 0;
 f->diagnosticLastPresent=0;f->diagnosticLastTransfer=0;
 f->attempts++;
 D3D11_MAPPED_SUBRESOURCE m={0};
 if(f->pending){
  HRESULT hr=ID3D11DeviceContext_Map(f->ctx,(ID3D11Resource*)f->stage,0,D3D11_MAP_READ,D3D11_MAP_FLAG_DO_NOT_WAIT,&m);
  if(hr==DXGI_ERROR_WAS_STILL_DRAWING){f->gpuBusy++;return -2;}
  if(FAILED(hr))return -1;
  ID3D11DeviceContext_Unmap(f->ctx,(ID3D11Resource*)f->stage,0);f->pending=0;
 }
 // Follow DXGI's recommended ownership lifetime. While we encode/send a
 // captured frame the compositor can track updates instead of repeatedly
 // copying them into an unowned duplication surface. Release immediately
 // before acquisition (and on fallback/close), never reuse the old image.
 if(FAILED(releaseDupFrame(f)))return -1;
 IDXGIResource* resource=NULL;ID3D11Texture2D* frame=NULL;
 DXGI_OUTDUPL_FRAME_INFO info={0};
 HRESULT hr=IDXGIOutputDuplication_AcquireNextFrame(f->dup,0,&info,&resource);
 if(hr==DXGI_ERROR_WAIT_TIMEOUT){f->timeouts++;return 0;}
 if(FAILED(hr))return -1;
 f->ownsFrame=1;
 f->diagnosticLastPresent=info.LastPresentTime.QuadPart;
 int answer=0;
 if(info.LastMouseUpdateTime.QuadPart){f->pointerKnown=1;f->hasPointer=info.PointerPosition.Visible!=0;}
 // DXGI can bake the cursor into the desktop on some systems. Accept a
 // texture only when DXGI has reported a separate hardware pointer. Keep
 // the existing GDI path for unknown/baked cursors or custom cursor shapes.
 CURSORINFO ci={0};ci.cbSize=sizeof(ci);
 if(!info.LastPresentTime.QuadPart){f->noPresent++;goto release;}
 if(info.ProtectedContentMaskedOut){f->protectedRejected++;f->pointerRejected++;answer=-3;goto release;}
 if(diagnosticPresentAfter>0&&info.LastPresentTime.QuadPart<=diagnosticPresentAfter){answer=-4;goto release;}
 if(!f->pointerKnown){f->pointerUnknown++;f->pointerRejected++;answer=-3;goto release;}
 if(!f->hasPointer){f->pointerBaked++;f->pointerRejected++;answer=-3;goto release;}
 if(!GetCursorInfo(&ci)||!(ci.flags&CURSOR_SHOWING)){f->cursorUnavailable++;f->pointerRejected++;answer=-3;goto release;}
 if(ci.ptScreenPos.x<f->x||ci.ptScreenPos.x>=f->x+f->w||ci.ptScreenPos.y<f->y||ci.ptScreenPos.y>=f->y+f->h){f->cursorOutside++;f->pointerRejected++;answer=-3;goto release;}
 if(!hide&&(!arrow||ci.hCursor!=LoadCursorW(NULL,MAKEINTRESOURCEW(32512)))){f->shapeRejected++;f->pointerRejected++;answer=-3;goto release;}
 // If DXGI's desktop image already resides in CPU memory, map that image
 // directly. This avoids both CopyResource and waiting for the GPU queue.
 // The standard padded-row conversion and the same cursor checks still
 // apply; a map failure falls back to the staging texture below.
 if(f->inSystemMemory&&!diagnosticForceStaging){
  DXGI_MAPPED_RECT mapped={0};
  hr=IDXGIOutputDuplication_MapDesktopSurface(f->dup,&mapped);
  if(SUCCEEDED(hr)){
   if(mapped.pBits&&mapped.Pitch>0&&rgbaRows(pixels,mapped.pBits,f->w,f->h,(UINT)mapped.Pitch)){
    f->systemMaps++;f->diagnosticLastTransfer=1;answer=1;
   }
   if(FAILED(IDXGIOutputDuplication_UnMapDesktopSurface(f->dup))){answer=-1;goto release;}
   if(answer==1)goto cursor;
   f->systemMapFailures++;answer=-1;goto release;
  }
  f->systemMapFailures++;
  // ACCESS_LOST and other unexpected errors invalidate the acquired
  // image; only UNSUPPORTED permits the documented staging fallback.
  if(hr!=DXGI_ERROR_UNSUPPORTED){answer=-1;goto release;}
  f->inSystemMemory=0; // do not repeat a failed mapping on every capture
 }
 if(!resource||FAILED(IDXGIResource_QueryInterface(resource,&IID_ID3D11Texture2D,(void**)&frame))){answer=-1;goto release;}
 D3D11_TEXTURE2D_DESC desc={0};ID3D11Texture2D_GetDesc(frame,&desc);
 if(desc.Width!=(UINT)f->w||desc.Height!=(UINT)f->h||desc.Format!=DXGI_FORMAT_B8G8R8A8_UNORM||
    desc.ArraySize!=1||desc.MipLevels!=1||desc.SampleDesc.Count!=1){answer=-1;goto release;}
 f->readbacks++;ID3D11DeviceContext_CopyResource(f->ctx,(ID3D11Resource*)f->stage,(ID3D11Resource*)frame);
 f->pending=1;
 // Bound GPU read-back polling to one millisecond. A busy GPU must not
 // make a capture wait for the command queue; GDI takes over this frame.
 LARGE_INTEGER start,now;QueryPerformanceCounter(&start);
 ID3D11DeviceContext_Flush(f->ctx);
 do{
  hr=ID3D11DeviceContext_Map(f->ctx,(ID3D11Resource*)f->stage,0,D3D11_MAP_READ,D3D11_MAP_FLAG_DO_NOT_WAIT,&m);
  if(hr!=DXGI_ERROR_WAS_STILL_DRAWING)break;
  QueryPerformanceCounter(&now);
 }while(f->clock.QuadPart>0&&now.QuadPart-start.QuadPart<f->clock.QuadPart/1000);
 if(hr==DXGI_ERROR_WAS_STILL_DRAWING){f->gpuBusy++;answer=-2;goto release;}
 if(FAILED(hr)){answer=-1;goto release;}
 f->pending=0;
 if(rgbaRows(pixels,(const unsigned char*)m.pData,f->w,f->h,m.RowPitch)){
  f->diagnosticLastTransfer=2;answer=1;
 }
 ID3D11DeviceContext_Unmap(f->ctx,(ID3D11Resource*)f->stage,0);
 if(answer!=1){answer=-3;goto release;}
 cursor:
 ci.cbSize=sizeof(ci);
 if(GetCursorInfo(&ci)&&(ci.flags&CURSOR_SHOWING)&&
    ci.ptScreenPos.x>=f->x&&ci.ptScreenPos.x<f->x+f->w&&ci.ptScreenPos.y>=f->y&&ci.ptScreenPos.y<f->y+f->h&&
    (hide||(arrow&&ci.hCursor==LoadCursorW(NULL,MAKEINTRESOURCEW(32512))))){
  if(!hide&&arrow&&(ci.flags&CURSOR_SHOWING)){
   int x=ci.ptScreenPos.x-f->x,y=ci.ptScreenPos.y-f->y;
   if(x>=0&&x<f->w&&y>=0&&y<f->h){
    unsigned int u=(unsigned int)((int64_t)x*65535/(f->w>1?f->w-1:1));
    unsigned int v=(unsigned int)((int64_t)y*65535/(f->h>1?f->h-1:1));
    arrow[0]=1;arrow[1]=u>>8;arrow[2]=u;arrow[3]=v>>8;arrow[4]=v;
   }
  }
  answer=1;
 }else{f->pointerRejected++;f->cursorUnavailable++;answer=-3;}
 release:
 if(frame)ID3D11Texture2D_Release(frame);
 if(resource)IDXGIResource_Release(resource);
 if(answer!=1&&FAILED(releaseDupFrame(f)))answer=-1;
 return answer;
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
import("bytes";"image";"image/jpeg";"sync";"time")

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
 dup *C.DupStore
 dupSetup *desktopSetup
 dupDisplay display
 dupRetry,dupPause time.Time
 dupChecked,lastFast bool
 diagnosticForceStaging bool
 diagnosticPresentAfter int64
 diagnosticStaleRejected int
 dupBusy int
 dupAttempts,dupProbeMisses int
 dupCounters [14]uint32
 dupPixels []byte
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
type desktopDuplication = C.DupStore

// The setup worker owns the native handle until it buffers the result.
// After that, the capture loop takes it or cancellation disposes of it.
type desktopSetup struct{
 d        display
 ready    chan *desktopDuplication
 dispose  func(*desktopDuplication)
 mu       sync.Mutex
 canceled bool
}

var desktopSetupSlot=make(chan struct{},1)

func startDesktopSetup(d display)*desktopSetup{
 return enqueueDesktopSetup(d, desktopSetupSlot, func(d display) *desktopDuplication {
  return C.openDup(C.int(d.x), C.int(d.y), C.int(d.w), C.int(d.h))
 }, func(dup *desktopDuplication) {
  C.closeDup(dup)
 })
}

// Serialize native D3D initialization across sessions, but do not reserve
// the slot while an initialized session waits for its next capture credit.
func enqueueDesktopSetup(d display, slot chan struct{}, open func(display) *desktopDuplication, dispose func(*desktopDuplication)) *desktopSetup {
 select {
 case slot <- struct{}{}:
 default:
  return nil
 }
 setup := &desktopSetup{d: d, ready: make(chan *desktopDuplication, 1), dispose: dispose}
 go func(){
  defer func() { <-slot }()
  dup := open(d)
  setup.mu.Lock()
  if !setup.canceled {
   setup.ready <- dup
   setup.mu.Unlock()
   return
  }
  setup.mu.Unlock()
  if dup != nil {
   setup.dispose(dup)
  }
 }()
 return setup
}

func (s *desktopSetup) cancel() {
 s.mu.Lock()
 s.canceled = true
 var dup *desktopDuplication
 select {
 case dup = <-s.ready:
 default:
 }
 s.mu.Unlock()
 if dup != nil {
  s.dispose(dup)
 }
}

func(f *captureState)closeDup(){
 if f.dup!=nil{for i,v:=range nativeDupCounters(f.dup){f.dupCounters[i]+=v}}
 C.closeDup(f.dup);f.dup=nil;f.dupChecked=false;f.dupAttempts=0;f.dupProbeMisses=0;f.dupPixels=nil;f.dupBusy=0;f.dupPause=time.Time{}
}
func(f *captureState)releaseSurface(){
 if f.dupSetup!=nil{f.dupSetup.cancel();f.dupSetup=nil}
 f.closeDup();C.clearStore(&f.surface)
}
func(f *captureState)observeDup(r C.int){
 if r==-1{f.closeDup();f.dupRetry=time.Now().Add(30*time.Second);return}
 if r==-2{f.dupBusy++;if f.dupBusy>=2{f.dupPause=time.Now().Add(250*time.Millisecond);f.dupBusy=0};return}
 f.dupBusy=0
}
// Before parity is proven, DXGI is only a speculative duplicate of GDI.
// Repeated explicit failures must not keep imposing double-capture work
// every 100ms. Idle/no-present probes are neutral; once unhealthy, retry
// within 800ms rather than permanently giving up on a recovered driver.
// This never changes the verified GPU path or blocks an authoritative GDI.
func(f *captureState)scheduleDupProbe(now time.Time,rejected bool){
 if f.dupChecked{return}
 if rejected&&f.dupProbeMisses<4{f.dupProbeMisses++}
 delay:=100*time.Millisecond<<max(0,f.dupProbeMisses-1)
 checkAt:=now.Add(delay)
 if f.dupPause.Before(checkAt){f.dupPause=checkAt}
}
// The mapped staging surface may have GPU alignment padding. Test the
// production row conversion without requiring any particular GPU model.
func dupRGBA(dst,src []byte,w,h,pitch int)bool{
 return dupRGBAPath(dst,src,w,h,pitch,false)
}
func dupRGBAPath(dst,src []byte,w,h,pitch int,baseline bool)bool{
 if w<1||h<1||w>3840||h>3840||pitch<w*4||pitch>len(src)||h>len(src)/pitch||len(dst)<w*h*4{return false}
 if baseline{return C.rgbaRowsBase((*C.uchar)(&dst[0]),(*C.uchar)(&src[0]),C.int(w),C.int(h),C.UINT(pitch))!=0}
 return C.rgbaRows((*C.uchar)(&dst[0]),(*C.uchar)(&src[0]),C.int(w),C.int(h),C.UINT(pitch))!=0
}
func dupRGBAMethod()int{return int(C.rgbaMethod())}
func desktopDupEligible(p video)bool{
 return p.fast&&p.width==p.w&&p.height==p.h&&p.width>=2&&p.height>=2&&p.width<=3840&&p.height<=3840&&p.width*p.height<=8294400&&(p.hide||p.cursor!=nil)
}
func(f *captureState)readPixels(p video,raw []byte)bool{
 f.lastFast=false
 var hide C.int
 if p.hide{hide=1}
 var arrow *C.uchar
 if p.cursor!=nil{*p.cursor=[5]byte{};arrow=(*C.uchar)(&p.cursor[0])}
 gdi:=func()bool{
  // A failed GPU attempt may have filled arrow metadata before returning.
  if p.cursor!=nil{*p.cursor=[5]byte{}}
  return C.screen(&f.surface,(*C.uchar)(&raw[0]),C.int(p.x),C.int(p.y),C.int(p.w),C.int(p.h),C.int(p.width),C.int(p.height),hide,arrow)!=0
 }
 eligible:=desktopDupEligible(p)
 if f.dupSetup!=nil{
  select{
  case result:=<-f.dupSetup.ready:
   d:=f.dupSetup.d;f.dupSetup=nil
   if eligible&&d==p.display{
    f.closeDup();f.dup=result;f.dupDisplay=d
    if result==nil{f.dupRetry=time.Now().Add(30*time.Second)}
   }else{C.closeDup(result)}
  default:
  }
 }
 if f.dupDisplay!=p.display{f.dupRetry=time.Time{}}
 if f.dup!=nil&&(!eligible||f.dupDisplay!=p.display){f.closeDup();f.dupRetry=time.Time{}}
 if !eligible{return gdi()}
 if f.dup==nil{
  // Preserve the first frame. Hardware initialization starts only after
  // the ordinary pixels are already available to this capture.
  ok:=gdi()
  if ok&&f.dupSetup==nil&&time.Now().After(f.dupRetry){f.dupSetup=startDesktopSetup(p.display)}
  return ok
 }
 if time.Now().Before(f.dupPause){return gdi()}
 var forceStaging C.int
 if f.diagnosticForceStaging{forceStaging=1}
 if f.dupChecked{
  r:=C.dupScreen(f.dup,(*C.uchar)(&raw[0]),hide,arrow,forceStaging,C.int64_t(f.diagnosticPresentAfter))
  if r==-4{f.diagnosticStaleRejected++}
  if r==1{f.dupBusy=0;f.lastFast=true;return true}
  f.observeDup(r)
  return gdi()
 }
 // Validate the exact native pixels against existing GDI on this output
 // before switching, and continue sending GDI until parity is confirmed.
 // A moving desktop may make two consecutive captures differ; do not lower
 // the comparison threshold and do not opt in on an ambiguous result.
 f.dupPixels=resize(f.dupPixels,len(raw))
 r:=C.dupScreen(f.dup,(*C.uchar)(&f.dupPixels[0]),hide,arrow,forceStaging,C.int64_t(f.diagnosticPresentAfter))
 if r==-4{f.diagnosticStaleRejected++}
 // The still-unverified texture is used only as a parity probe. Do not
 // extend its native ownership across the authoritative GDI capture.
 if r==1&&C.releaseDupFrame(f.dup)<0{r=-1}
 ok:=gdi()
 if r==1&&ok{
  f.dupBusy=0;f.dupAttempts++
  if bytes.Equal(raw,f.dupPixels){f.dupChecked=true;f.dupProbeMisses=0;f.dupPause=time.Time{};f.dupPixels=nil
  }else if f.dupAttempts>=3{f.closeDup();f.dupRetry=time.Now().Add(30*time.Second)}
 }else{f.observeDup(r)}
 // Give only unverified duplicate captures a progressively wider retry
 // interval after unusable frames or parity disagreement. A desktop with
 // no new presentation need not accumulate failures. GDI stays fresh.
 if f.dup!=nil&&!f.dupChecked{f.scheduleDupProbe(time.Now(),r!=0&&r!=-4)}
 return ok
}
// Capture-only test diagnostics; no desktop pixels or identifiers are kept.
func nativeDupCounters(d *C.DupStore)[14]uint32{
 if d==nil{return [14]uint32{}}
 return [14]uint32{uint32(d.attempts),uint32(d.timeouts),uint32(d.noPresent),uint32(d.pointerRejected),uint32(d.readbacks),uint32(d.gpuBusy),uint32(d.pointerUnknown),uint32(d.pointerBaked),uint32(d.cursorUnavailable),uint32(d.cursorOutside),uint32(d.shapeRejected),uint32(d.protectedRejected),uint32(d.systemMaps),uint32(d.systemMapFailures)}
}
func(f *captureState)dupDiagnostics()[14]uint32{
 counts:=f.dupCounters
 for i,v:=range nativeDupCounters(f.dup){counts[i]+=v}
 return counts
}
// Hosted diagnostics retain only relative timing and the readback route.
func(f *captureState)dupDiagnosticPresent()(ticks int64, transfer int){
 if f.dup==nil{return 0,0}
 return int64(f.dup.diagnosticLastPresent),int(f.dup.diagnosticLastTransfer)
}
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
 if !f.readPixels(p,raw){return nil}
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
