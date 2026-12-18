#include <shellapi.h>
bool pigMainWindow = false;
static HWND pigHandle = nullptr;
extern "C" __declspec(dllexport) void PigFullscreen(int value) {
  if (pigHandle) PostMessageW(pigHandle, WM_APP + 0x332, value ? 1 : 0, 0);
}
namespace {
constexpr UINT kPigTray = WM_APP + 0x331;
bool PigTray(HWND h, UINT msg, WPARAM wp, LPARAM lp) {
  if (!pigMainWindow) return false;
  pigHandle=h;
  static WINDOWPLACEMENT placement{};
  static LONG_PTR previousStyle=0;
  if(msg==WM_APP+0x332){
    if(wp && !previousStyle){
      MONITORINFO mi{};
      mi.cbSize=sizeof(mi);
      placement.length=sizeof(placement);
      if(GetMonitorInfoW(MonitorFromWindow(h,MONITOR_DEFAULTTONEAREST),&mi) && GetWindowPlacement(h,&placement)){
        previousStyle=GetWindowLongPtrW(h,GWL_STYLE);
        SetWindowLongPtrW(h,GWL_STYLE,previousStyle & ~static_cast<LONG_PTR>(WS_OVERLAPPEDWINDOW));
        RECT r=mi.rcMonitor;
        SetWindowPos(h,HWND_TOP,r.left,r.top,r.right-r.left,r.bottom-r.top,SWP_FRAMECHANGED);
      }
    }else if(!wp && previousStyle){
      SetWindowLongPtrW(h,GWL_STYLE,previousStyle);
      previousStyle=0;
      SetWindowPlacement(h,&placement);
      SetWindowPos(h,nullptr,0,0,0,0,SWP_FRAMECHANGED|SWP_NOMOVE|SWP_NOSIZE|SWP_NOZORDER);
    }
    return true;
  }
  static const UINT taskbar = RegisterWindowMessageW(L"TaskbarCreated");
  static bool hidden = false;
  NOTIFYICONDATAW icon{};
  icon.cbSize = sizeof(icon);
  icon.hWnd = h;
  icon.uID = 719;
  if (msg == WM_CLOSE || (taskbar && msg == taskbar && hidden)) {
    icon.uFlags = NIF_MESSAGE | NIF_ICON | NIF_TIP;
    icon.uCallbackMessage = kPigTray;
    icon.hIcon = reinterpret_cast<HICON>(GetClassLongPtrW(h, GCLP_HICON));
    if (!icon.hIcon) icon.hIcon = LoadIconW(nullptr, IDI_APPLICATION);
    wcscpy_s(icon.szTip, L"PigDesk");
    hidden = Shell_NotifyIconW(NIM_ADD, &icon) || Shell_NotifyIconW(NIM_MODIFY, &icon);
    ShowWindow(h, hidden ? SW_HIDE : SW_MINIMIZE);
    return true;
  }
  if (msg == WM_DESTROY || (msg == WM_SHOWWINDOW && hidden && wp)) {
    Shell_NotifyIconW(NIM_DELETE, &icon);
    hidden = false;
  }
  if (msg != kPigTray) return false;
  int choice = lp == WM_LBUTTONUP ? 1 : 0;
  if (lp == WM_RBUTTONUP) {
    POINT pt{};
    GetCursorPos(&pt);
    HMENU menu = CreatePopupMenu();
    wchar_t lang[16]{};
    GetEnvironmentVariableW(L"PIGDESK_UI_LANG", lang, 16);
    const bool simplified = wcscmp(lang,L"hans")==0;
    const bool traditional = wcscmp(lang,L"hant")==0;
    AppendMenuW(menu, MF_STRING, 1, simplified ? L"\u6253\u5f00 PigDesk" :
        traditional ? L"\u958b\u555f PigDesk" : L"Open PigDesk");
    AppendMenuW(menu, MF_STRING, 2, simplified ? L"\u9000\u51fa PigDesk" :
        traditional ? L"\u7d50\u675f PigDesk" : L"Exit PigDesk");
    SetForegroundWindow(h);
    choice = TrackPopupMenu(menu, TPM_RETURNCMD | TPM_RIGHTBUTTON,
                            pt.x, pt.y, 0, h, nullptr);
    DestroyMenu(menu);
    PostMessageW(h, WM_NULL, 0, 0);
  }
  if (choice == 1) {
    hidden = false;
    Shell_NotifyIconW(NIM_DELETE, &icon);
    ShowWindow(h, IsIconic(h) ? SW_RESTORE : SW_SHOW);
    SetForegroundWindow(h);
  } else if (choice == 2) {
    DestroyWindow(h);
  }
  return true;
}
}
