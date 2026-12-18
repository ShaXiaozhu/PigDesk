// Media Foundation H.264 over the existing authenticated PigDesk stream.
// A decoded frame is accepted only if the MFT supplied a DXGI hardware surface.
#include <windows.h>
#include <d3d11.h>
#include <d3d10.h>
#include <mfapi.h>
#include <mfidl.h>
#include <mferror.h>
#include <mftransform.h>
#include <codecapi.h>
#include <wmcodecdsp.h>
#include <wrl/client.h>
#include <mutex>
#include <algorithm>
#include <cstring>
#pragma comment(lib,"mfplat.lib")
#pragma comment(lib,"mfuuid.lib")
#pragma comment(lib,"wmcodecdspuuid.lib")
#pragma comment(lib,"d3d11.lib")
#pragma comment(lib,"ole32.lib")
#pragma comment(lib,"strmiids.lib")
using Microsoft::WRL::ComPtr;
namespace {
#define OK(x) do{if(FAILED(x))return false;}while(0)
using B=unsigned char;
inline B sat(int v){return (B)(v<0?0:v>255?255:v);}
inline B luma(const B* p){
 return B(((66*p[0]+129*p[1]+25*p[2]+128)>>8)+16);
}
// Consume each 2x2 macropixel once. Chroma is sampled at the same
// top-left position as before. Dimensions are validated by process().
void nv12(const B* src,B* out,int w,int h){
 B* uv=out+w*h;
 for(int y=0;y<h;y+=2){
  const B* p=src+4*y*w;
  B* row=out+y*w;
  for(int x=0;x<w;x+=2,p+=8){
   row[x]=luma(p);row[x+1]=luma(p+4);
   row[x+w]=luma(p+4*w);row[x+w+1]=luma(p+4*w+4);
   int r=p[0],g=p[1],b=p[2];
   *uv++=B(((-38*r-74*g+112*b+128)>>8)+128);
   *uv++=B(((112*r-94*g-18*b+128)>>8)+128);
  }
 }
}
struct Pipeline{
 ComPtr<IMFTransform> m;
 ComPtr<ID3D11Device> dev;
 ComPtr<ID3D11DeviceContext> dc;
 ComPtr<IMFDXGIDeviceManager> mgr;
 ComPtr<ID3D11Texture2D> staging;
 int w=0,h=0,fps=0;LONGLONG t=0;
 bool type(bool output,bool compressed){
  ComPtr<IMFMediaType> a;OK(MFCreateMediaType(&a));
  a->SetGUID(MF_MT_MAJOR_TYPE,MFMediaType_Video);
  a->SetGUID(MF_MT_SUBTYPE,compressed?MFVideoFormat_H264:MFVideoFormat_NV12);
  a->SetUINT32(MF_MT_INTERLACE_MODE,MFVideoInterlace_Progressive);
  MFSetAttributeSize(a.Get(),MF_MT_FRAME_SIZE,w,h);
  MFSetAttributeRatio(a.Get(),MF_MT_FRAME_RATE,fps,1);
  MFSetAttributeRatio(a.Get(),MF_MT_PIXEL_ASPECT_RATIO,1,1);
  if(output&&compressed){
   a->SetUINT32(MF_MT_AVG_BITRATE,(UINT32)std::clamp<long long>((long long)w*h*fps/6,600000,30000000));
   a->SetUINT32(MF_MT_MPEG2_PROFILE,eAVEncH264VProfile_Base);
  }
  if(output){OK(m->SetOutputType(0,a.Get(),0));}
  else{OK(m->SetInputType(0,a.Get(),0));}
  return true;
 }
 bool outputType(){
  for(DWORD i=0;i<32;i++){
   ComPtr<IMFMediaType> a;OK(m->GetOutputAvailableType(0,i,&a));
   GUID id={};a->GetGUID(MF_MT_SUBTYPE,&id);
   if(id==MFVideoFormat_NV12&&SUCCEEDED(m->SetOutputType(0,a.Get(),0)))return true;
  }
  return false;
 }
 bool start(int width,int height,int rate,bool enc){
  w=width;h=height;fps=rate;
  static HRESULT init=MFStartup(MF_VERSION);
  OK(init);
  OK(CoCreateInstance(enc?CLSID_CMSH264EncoderMFT:CLSID_CMSH264DecoderMFT,nullptr,CLSCTX_INPROC_SERVER,IID_PPV_ARGS(&m)));
  ComPtr<ICodecAPI> api;
  if(SUCCEEDED(m.As(&api))){
   VARIANT v={};v.vt=VT_BOOL;v.boolVal=VARIANT_TRUE;
   api->SetValue(&CODECAPI_AVLowLatencyMode,&v);
   if(enc){
    v.vt=VT_UI4;v.ulVal=rate;api->SetValue(&CODECAPI_AVEncMPVGOPSize,&v);
    v.ulVal=0;api->SetValue(&CODECAPI_AVEncMPVDefaultBPictureCount,&v);
    v.ulVal=25;api->SetValue(&CODECAPI_AVEncCommonQualityVsSpeed,&v);
   }
  }
  if(enc){
   if(!type(true,true)||!type(false,false))return false;
  }else{
   OK(D3D11CreateDevice(nullptr,D3D_DRIVER_TYPE_HARDWARE,nullptr,D3D11_CREATE_DEVICE_VIDEO_SUPPORT,nullptr,0,D3D11_SDK_VERSION,&dev,nullptr,&dc));
   ComPtr<ID3D10Multithread> mt;OK(dev.As(&mt));mt->SetMultithreadProtected(TRUE);
   UINT token=0;OK(MFCreateDXGIDeviceManager(&token,&mgr));OK(mgr->ResetDevice(dev.Get(),token));
   OK(m->ProcessMessage(MFT_MESSAGE_SET_D3D_MANAGER,reinterpret_cast<ULONG_PTR>(mgr.Get())));
   if(!type(false,true)||!outputType())return false;
  }
  OK(m->ProcessMessage(MFT_MESSAGE_NOTIFY_BEGIN_STREAMING,0));
  OK(m->ProcessMessage(MFT_MESSAGE_NOTIFY_START_OF_STREAM,0));return true;
 }
 bool submit(const B* src,int size,bool enc){
  DWORD n=enc?w*h*3/2:size;
  ComPtr<IMFSample> s;ComPtr<IMFMediaBuffer> b;
  OK(MFCreateSample(&s));OK(MFCreateMemoryBuffer(n,&b));
  B* p=nullptr;OK(b->Lock(&p,nullptr,nullptr));
  if(enc)nv12(src,p,w,h);else memcpy(p,src,n);
  b->Unlock();b->SetCurrentLength(n);s->AddBuffer(b.Get());
  s->SetSampleTime(t);s->SetSampleDuration(10000000/fps);t+=10000000/fps;
  OK(m->ProcessInput(0,s.Get(),0));return true;
 }
 bool pixels(IMFSample* s,B* out){
  ComPtr<IMFMediaBuffer> b;ComPtr<IMFDXGIBuffer> dx;
  OK(s->GetBufferByIndex(0,&b));OK(b.As(&dx));
  ComPtr<ID3D11Texture2D> tex;UINT sub=0;
  OK(dx->GetResource(IID_PPV_ARGS(&tex)));OK(dx->GetSubresourceIndex(&sub));
  D3D11_TEXTURE2D_DESC d={};tex->GetDesc(&d);
  if(d.Format!=DXGI_FORMAT_NV12||d.Width<(UINT)w||d.Height<(UINT)h||d.Width>4096||d.Height>4096)return false;
  if(staging){D3D11_TEXTURE2D_DESC prev={};staging->GetDesc(&prev);if(prev.Width!=d.Width||prev.Height!=d.Height)staging.Reset();}
  if(!staging){
   d.ArraySize=1;d.MipLevels=1;d.Usage=D3D11_USAGE_STAGING;d.BindFlags=d.MiscFlags=0;d.CPUAccessFlags=D3D11_CPU_ACCESS_READ;
   OK(dev->CreateTexture2D(&d,nullptr,&staging));
  }
  dc->CopySubresourceRegion(staging.Get(),0,0,0,0,tex.Get(),sub,nullptr);
  D3D11_MAPPED_SUBRESOURCE r={};OK(dc->Map(staging.Get(),0,D3D11_MAP_READ,0,&r));
  auto y0=(B*)r.pData;auto uv=y0+r.RowPitch*d.Height;
  for(int y=0;y<h;y++)for(int x=0;x<w;x++){
   int a=298*(y0[y*r.RowPitch+x]-16),i=(y/2)*r.RowPitch+(x&~1);
   int u=uv[i]-128,v=uv[i+1]-128;
   *out++=sat((a+409*v+128)>>8);*out++=sat((a-100*u-208*v+128)>>8);
   *out++=sat((a+516*u+128)>>8);*out++=255;
  }
  dc->Unmap(staging.Get(),0);return true;
 }
 int pull(B* dest,int cap,bool enc){
  for(int tries=0;tries<3;tries++){
   MFT_OUTPUT_STREAM_INFO info={};if(FAILED(m->GetOutputStreamInfo(0,&info)))return -1;
   ComPtr<IMFSample> sample;MFT_OUTPUT_DATA_BUFFER buf={};
   if(!(info.dwFlags&MFT_OUTPUT_STREAM_PROVIDES_SAMPLES)){
    ComPtr<IMFMediaBuffer> b;
    if(info.cbSize>64000000||FAILED(MFCreateSample(&sample))||FAILED(MFCreateMemoryBuffer((std::max)(info.cbSize,(DWORD)cap),&b)))return -1;
    sample->AddBuffer(b.Get());buf.pSample=sample.Get();
   }
   DWORD status=0;auto hr=m->ProcessOutput(0,1,&buf,&status);
   if(buf.pEvents)buf.pEvents->Release();
   if(!sample&&buf.pSample)sample.Attach(buf.pSample);
   if(hr==MF_E_TRANSFORM_NEED_MORE_INPUT)return 0;
   if(hr==MF_E_TRANSFORM_STREAM_CHANGE&&!enc&&outputType())continue;
   if(FAILED(hr)||!sample)return -1;
   if(!enc)return pixels(sample.Get(),dest)?1:-1;
   ComPtr<IMFMediaBuffer> b;B* p=nullptr;DWORD n=0;
   if(FAILED(sample->ConvertToContiguousBuffer(&b))||FAILED(b->Lock(&p,nullptr,&n)))return -1;
   if(n<=(DWORD)cap)memcpy(dest,p,n);
   b->Unlock();return n<=(DWORD)cap?(int)n:-1;
  }
  return -1;
 }
};
int process(bool enc,const B* src,int size,int w,int h,int fps,B* out,int cap){
 static std::mutex locks[2];static Pipeline pipe[2];
 std::lock_guard<std::mutex> lock(locks[enc]);Pipeline& p=pipe[enc];
 thread_local HRESULT co=CoInitializeEx(nullptr,COINIT_MULTITHREADED);
 if(FAILED(co)&&co!=RPC_E_CHANGED_MODE)return -1;
 if(!src){p=Pipeline{};return 0;}
 if(w<2||h<2||w>3840||h>3840||w*h>8294400||(w|h)&1||fps<1||fps>60)return -1;
 if(!p.m||p.w!=w||p.h!=h||p.fps!=fps){
  p=Pipeline{};
  if(!p.start(w,h,fps,enc)){p=Pipeline{};return -1;}
 }
 if(!p.submit(src,size,enc)){p=Pipeline{};return -1;}
 int r=p.pull(out,cap,enc);if(r<0)p=Pipeline{};return r;
}
}
extern "C" __declspec(dllexport) int PigEncode(const B* src,int w,int h,int fps,B* out,int cap){
 return process(true,src,0,w,h,fps,out,cap);
}
extern "C" __declspec(dllexport) int PigDecode(const B* src,int size,int w,int h,B* out){
 return process(false,src,size,w,h,30,out,w*h*4);
}

#include <UIAutomation.h>
// UI Automation can retain focus in an edit after a click on the page.
// Check the physical hit as well. Never read the value or accessible name.
static int hitEditor(POINT pt){
  ComPtr<IUIAutomation> client;
  ComPtr<IUIAutomationElement> focus,hit;
  if(FAILED(CoCreateInstance(__uuidof(CUIAutomation),nullptr,CLSCTX_INPROC_SERVER,IID_PPV_ARGS(client.GetAddressOf()))) ||
     FAILED(client->GetFocusedElement(&focus)) || !focus ||
     FAILED(client->ElementFromPoint(pt,&hit)) || !hit)return 0;
  CONTROLTYPEID type=0;
  BOOL enabled=FALSE,active=FALSE,hidden=TRUE;
  RECT box={};
  if(FAILED(focus->get_CurrentControlType(&type)) ||
     FAILED(focus->get_CurrentBoundingRectangle(&box)))return 0;
  if(type!=UIA_EditControlTypeId || !PtInRect(&box,pt))return 2;
  if(FAILED(focus->get_CurrentIsEnabled(&enabled)) || !enabled ||
     FAILED(focus->get_CurrentHasKeyboardFocus(&active)) || !active ||
     FAILED(focus->get_CurrentIsOffscreen(&hidden)) || hidden)return 0;
  ComPtr<IUIAutomationValuePattern> pattern;
  BOOL locked=TRUE;
  if(FAILED(focus->GetCurrentPatternAs(UIA_ValuePatternId,IID_PPV_ARGS(pattern.GetAddressOf()))) ||
     !pattern || FAILED(pattern->get_CurrentIsReadOnly(&locked)))return 0;
  if(locked)return 2;
  BOOL same=FALSE;
  if(FAILED(client->CompareElements(focus.Get(),hit.Get(),&same)))return 0;
  if(same)return 3;
  // Some providers return the text child. Do not climb through buttons,
  // list items or unrelated controls inside a composite search box.
  CONTROLTYPEID child=0;
  if(FAILED(hit->get_CurrentControlType(&child))||child!=UIA_TextControlTypeId)return 2;
  ComPtr<IUIAutomationTreeWalker> walker;
  ComPtr<IUIAutomationElement> parent;
  if(FAILED(client->get_ControlViewWalker(&walker))||!walker||
     FAILED(walker->GetParentElement(hit.Get(),&parent))||!parent||
     FAILED(client->CompareElements(focus.Get(),parent.Get(),&same)))return 0;
  return same?3:2;
}
extern "C" __declspec(dllexport) int PigTextFocus(int x,int y){
  POINT pt={};
  if(x<0||y<0||!GetCursorPos(&pt))return 0;
  const int px=GetSystemMetrics(SM_XVIRTUALSCREEN)+MulDiv(x,GetSystemMetrics(SM_CXVIRTUALSCREEN)-1,65535);
  const int py=GetSystemMetrics(SM_YVIRTUALSCREEN)+MulDiv(y,GetSystemMetrics(SM_CYVIRTUALSCREEN)-1,65535);
  if(pt.x<px-2||pt.x>px+2||pt.y<py-2||pt.y>py+2)return 0;
  GUITHREADINFO info={};
  info.cbSize=sizeof(info);
  HWND hit=WindowFromPoint(pt);
  if(!hit||GetAncestor(hit,GA_ROOT)!=GetForegroundWindow())return 0;
  if(GetGUIThreadInfo(0,&info)&&info.hwndFocus==hit&&info.hwndCaret==hit&&
     info.rcCaret.bottom>info.rcCaret.top&&IsWindowEnabled(hit)){
    wchar_t cls[64]={};
    POINT local=pt;
    RECT area={};
    if(GetClassNameW(hit,cls,64)&&(!_wcsicmp(cls,L"Edit")||!_wcsnicmp(cls,L"RichEdit",8))&&
       ScreenToClient(hit,&local)&&GetClientRect(hit,&area)&&PtInRect(&area,local)){
      return (GetWindowLongPtrW(hit,GWL_STYLE)&ES_READONLY)?2:3;
    }
  }
  if(FAILED(CoInitializeEx(nullptr,COINIT_MULTITHREADED)))return 0;
  int result=hitEditor(pt);
  CoUninitialize();
  return result;
}
