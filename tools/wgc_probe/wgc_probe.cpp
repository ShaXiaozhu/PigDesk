// Disposable GitHub-hosted Windows diagnostic, not part of PigDesk clients.
// Test the documented Windows.Graphics.Capture monitor API with cursor
// disabled, an exact native SDR surface and full-pixel GDI comparison.
// Never disable the OS capture border, request additional privileges, save
// desktop pixels, or run on a user's desktop / self-hosted runner.
#include <windows.h>
#include <d3d11.h>
#include <d3d10.h>
#include <dxgi1_6.h>
#include <dwmapi.h>
#include <windows.graphics.capture.interop.h>
#include <windows.graphics.directx.direct3d11.interop.h>
#include <winrt/Windows.Foundation.h>
#include <winrt/Windows.Graphics.h>
#include <winrt/Windows.Graphics.Capture.h>
#include <winrt/Windows.Graphics.DirectX.h>
#include <winrt/Windows.Graphics.DirectX.Direct3D11.h>
#include <algorithm>
#include <chrono>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <memory>
#include <vector>

namespace cap = winrt::Windows::Graphics::Capture;
namespace dx = winrt::Windows::Graphics::DirectX;
namespace d3 = winrt::Windows::Graphics::DirectX::Direct3D11;
using Clock = std::chrono::steady_clock;
using Ms = std::chrono::duration<double,std::milli>;

namespace {
constexpr int samples = 30;
int phase = 0;
COLORREF color(int sample, int part) {
    return RGB((sample * 19 + part * 47 + 21) & 255,
               (sample * 31 + part * 29 + 57) & 255,
               (sample * 11 + part * 71 + 103) & 255);
}
LRESULT CALLBACK windowProc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
    if (msg == WM_ERASEBKGND) return 1;
    if (msg == WM_PAINT) {
        PAINTSTRUCT ps{};
        RECT rect{};
        HDC dc = BeginPaint(hwnd, &ps);
        GetClientRect(hwnd, &rect);
        const LONG midX = rect.right / 2, midY = rect.bottom / 2;
        for (int part = 0; part < 4; ++part) {
            RECT area{part & 1 ? midX : 0, part & 2 ? midY : 0,
                      part & 1 ? rect.right : midX, part & 2 ? rect.bottom : midY};
            HBRUSH brush = CreateSolidBrush(color(phase, part));
            if (brush) { FillRect(dc, &area, brush); DeleteObject(brush); }
        }
        EndPaint(hwnd, &ps);
        return 0;
    }
    return DefWindowProcW(hwnd, msg, wp, lp);
}

struct SyntheticWindow {
    static constexpr wchar_t name[] = L"PigDeskSyntheticWgc163";
    HWND hwnd = nullptr;
    HINSTANCE instance = GetModuleHandleW(nullptr);
    POINT previousPointer{};
    bool registered = false, restorePointer = false, visibleCursor = false;
    RECT bounds{};
    bool open(const RECT& area) {
        bounds = area;
        WNDCLASSW wc{};
        wc.hInstance = instance; wc.lpfnWndProc = windowProc;
        wc.lpszClassName = name; wc.hCursor = LoadCursorW(nullptr, IDC_ARROW);
        if (RegisterClassW(&wc) == 0) return false;
        registered = true;
        hwnd = CreateWindowExW(WS_EX_TOPMOST | WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE,
            name, nullptr, WS_POPUP,
            bounds.left, bounds.top, bounds.right - bounds.left, bounds.bottom - bounds.top,
            nullptr, nullptr, instance, nullptr);
        if (!hwnd) return false;
        restorePointer = GetCursorPos(&previousPointer) != FALSE;
        ShowWindow(hwnd, SW_SHOWNOACTIVATE);
        return SetWindowPos(hwnd, HWND_TOPMOST, bounds.left, bounds.top,
            bounds.right - bounds.left, bounds.bottom - bounds.top,
            SWP_NOACTIVATE | SWP_SHOWWINDOW) != FALSE;
    }
    bool paint(int sample) {
        phase = sample;
        const int w = bounds.right - bounds.left, h = bounds.bottom - bounds.top;
        SetCursorPos(bounds.left + w / 4 + sample % 2 * w / 2,
                     bounds.top + h / 4 + sample % 3 * h / 4);
        if (!RedrawWindow(hwnd, nullptr, nullptr, RDW_INVALIDATE | RDW_UPDATENOW)) return false;
        GdiFlush();
        if (FAILED(DwmFlush())) return false;
        CURSORINFO cursor{}; cursor.cbSize = sizeof(cursor);
        visibleCursor = GetCursorInfo(&cursor) && (cursor.flags & CURSOR_SHOWING) && PtInRect(&bounds, cursor.ptScreenPos);
        return true;
    }
    ~SyntheticWindow() {
        if (restorePointer) SetCursorPos(previousPointer.x, previousPointer.y);
        if (hwnd) DestroyWindow(hwnd);
        if (registered) UnregisterClassW(name, instance);
    }
};

void rgba(std::vector<uint8_t>& dst, const uint8_t* source, int w, int h, size_t stride) {
    for (int y = 0; y < h; ++y) {
        const uint8_t* line = source + stride * size_t(y);
        uint8_t* out = dst.data() + size_t(y) * w * 4;
        for (int x = 0; x < w; ++x, line += 4, out += 4) {
            out[0] = line[2]; out[1] = line[1]; out[2] = line[0]; out[3] = 255;
        }
    }
}
bool exact(const std::vector<uint8_t>& actual, int w, int h, int sample) {
    // Absolute comparison; even one wrong edge pixel is not an exact frame.
    for (int y = 0; y < h; ++y) {
        const uint8_t* p = actual.data() + size_t(y) * w * 4;
        for (int x = 0; x < w; ++x, p += 4) {
            const COLORREF c = color(sample, (x >= w / 2 ? 1 : 0) | (y >= h / 2 ? 2 : 0));
            if (p[0] != GetRValue(c) || p[1] != GetGValue(c) || p[2] != GetBValue(c) || p[3] != 255) return false;
        }
    }
    return true;
}
struct Gdi {
    HDC mem = nullptr; HBITMAP bmp = nullptr; HGDIOBJ old = nullptr;
    void* pixels = nullptr; RECT area{};
    bool open(RECT r) {
        area = r;
        HDC dc = GetDC(nullptr);
        if (!dc) return false;
        BITMAPINFO bi{};
        bi.bmiHeader.biSize = sizeof(BITMAPINFOHEADER);
        bi.bmiHeader.biWidth = r.right - r.left;
        bi.bmiHeader.biHeight = -(r.bottom - r.top);
        bi.bmiHeader.biPlanes = 1; bi.bmiHeader.biBitCount = 32;
        mem = CreateCompatibleDC(dc);
        bmp = CreateDIBSection(dc, &bi, DIB_RGB_COLORS, &pixels, nullptr, 0);
        ReleaseDC(nullptr, dc);
        if (!mem || !bmp || !pixels) return false;
        old = SelectObject(mem, bmp);
        return old && old != HGDI_ERROR;
    }
    bool capture(std::vector<uint8_t>& dst) {
        const int w = area.right - area.left, h = area.bottom - area.top;
        HDC dc = GetDC(nullptr);
        if (!dc) return false;
        bool ok = BitBlt(mem, 0, 0, w, h, dc, area.left, area.top, SRCCOPY | CAPTUREBLT) != FALSE;
        if (ok) { GdiFlush(); rgba(dst, static_cast<const uint8_t*>(pixels), w, h, size_t(w) * 4); }
        ReleaseDC(nullptr, dc);
        return ok;
    }
    ~Gdi() {
        if (mem && old && old != HGDI_ERROR) SelectObject(mem, old);
        if (bmp) DeleteObject(bmp);
        if (mem) DeleteDC(mem);
    }
};

// WGC frames expose compositor QPC time in 100ns units. Drop older frames
// and compare every pixel with a new, unique synthetic field before timing
// a sample as complete. Do not count a stale or partially drawn pattern.
int64_t qpc100ns() {
    LARGE_INTEGER now{}, freq{};
    if (!QueryPerformanceCounter(&now) || !QueryPerformanceFrequency(&freq) || freq.QuadPart <= 0) return -1;
    return (now.QuadPart / freq.QuadPart) * 10000000LL +
           (now.QuadPart % freq.QuadPart) * 10000000LL / freq.QuadPart;
}
winrt::com_ptr<IDXGIAdapter1> hardwareAdapter(HMONITOR monitor) {
    // Match the existing native DXGI eligibility: unrotated, hardware,
    // standard SDR output only. No WARP or software adapter substitution.
    winrt::com_ptr<IDXGIFactory1> factory;
    winrt::check_hresult(CreateDXGIFactory1(__uuidof(IDXGIFactory1), factory.put_void()));
    for (UINT i = 0; ; ++i) {
        winrt::com_ptr<IDXGIAdapter1> adapter;
        HRESULT hr = factory->EnumAdapters1(i, adapter.put());
        if (hr == DXGI_ERROR_NOT_FOUND) break;
        winrt::check_hresult(hr);
        DXGI_ADAPTER_DESC1 ad{};
        winrt::check_hresult(adapter->GetDesc1(&ad));
        if (ad.Flags & DXGI_ADAPTER_FLAG_SOFTWARE) continue;
        for (UINT j = 0; ; ++j) {
            winrt::com_ptr<IDXGIOutput> output;
            hr = adapter->EnumOutputs(j, output.put());
            if (hr == DXGI_ERROR_NOT_FOUND) break;
            winrt::check_hresult(hr);
            DXGI_OUTPUT_DESC od{};
            winrt::check_hresult(output->GetDesc(&od));
            if (od.Monitor != monitor || !od.AttachedToDesktop || od.Rotation != DXGI_MODE_ROTATION_IDENTITY) continue;
            auto ext = output.try_as<IDXGIOutput6>();
            DXGI_OUTPUT_DESC1 extended{};
            if (!ext || FAILED(ext->GetDesc1(&extended)) || extended.ColorSpace != DXGI_COLOR_SPACE_RGB_FULL_G22_NONE_P709) return {};
            return adapter;
        }
    }
    return {};
}

struct Signal {
    HANDLE event = CreateEventW(nullptr, FALSE, FALSE, nullptr);
    ~Signal() { if (event) CloseHandle(event); }
};
struct FrameLease {
    cap::Direct3D11CaptureFrame frame{nullptr};
    ~FrameLease() { if (frame) try { frame.Close(); } catch (...) {} }
};
struct Wgc {
    int w = 0, h = 0;
    const char* stageName = "uninitialized";
    cap::Direct3D11CaptureFramePool pool{nullptr};
    cap::GraphicsCaptureSession session{nullptr};
    winrt::event_token token{};
    bool subscribed = false;
    std::shared_ptr<Signal> signal;
    winrt::com_ptr<ID3D11Device> device;
    winrt::com_ptr<ID3D11DeviceContext> context;
    winrt::com_ptr<ID3D11Texture2D> staging;
    int stale = 0, wrong = 0, layout = 0, readbacks = 0;
    bool open(HMONITOR monitor, int width, int height) {
        w = width; h = height;
        stageName = "support";
        if (!cap::GraphicsCaptureSession::IsSupported()) return false;
        stageName = "monitor-adapter";
        const auto adapter = hardwareAdapter(monitor);
        if (!adapter) return false;
        stageName = "d3d-device";
        winrt::check_hresult(D3D11CreateDevice(adapter.get(), D3D_DRIVER_TYPE_UNKNOWN, nullptr,
            D3D11_CREATE_DEVICE_BGRA_SUPPORT, nullptr, 0, D3D11_SDK_VERSION,
            device.put(), nullptr, context.put()));
        auto mt = device.try_as<ID3D10Multithread>();
        if (!mt) mt = context.try_as<ID3D10Multithread>();
        if (!mt) return false;
        mt->SetMultithreadProtected(TRUE);
        auto nativeDxgi = device.as<IDXGIDevice>();
        d3::IDirect3DDevice wrapped{nullptr};
        winrt::check_hresult(CreateDirect3D11DeviceFromDXGIDevice(nativeDxgi.get(),
            reinterpret_cast<::IInspectable**>(winrt::put_abi(wrapped))));
        stageName = "capture-item";
        auto factory = winrt::get_activation_factory<cap::GraphicsCaptureItem, IGraphicsCaptureItemInterop>();
        cap::GraphicsCaptureItem item{nullptr};
        winrt::check_hresult(factory->CreateForMonitor(monitor, winrt::guid_of<cap::GraphicsCaptureItem>(), winrt::put_abi(item)));
        const auto size = item.Size();
        if (size.Width != w || size.Height != h) return false;
        stageName = "frame-pool";
        pool = cap::Direct3D11CaptureFramePool::CreateFreeThreaded(wrapped, dx::DirectXPixelFormat::B8G8R8A8UIntNormalized, 2, size);
        session = pool.CreateCaptureSession(item);
        stageName = "cursor-suppression";
        // Supported since Windows 10 2004. An absent/denied API is not a
        // signal to permit a baked cursor. Leave the OS border untouched.
        session.IsCursorCaptureEnabled(false);
        if (session.IsCursorCaptureEnabled()) return false;
        D3D11_TEXTURE2D_DESC desc{};
        desc.Width = UINT(w); desc.Height = UINT(h); desc.MipLevels = 1; desc.ArraySize = 1;
        desc.Format = DXGI_FORMAT_B8G8R8A8_UNORM; desc.SampleDesc.Count = 1;
        desc.Usage = D3D11_USAGE_STAGING; desc.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
        stageName = "staging";
        winrt::check_hresult(device->CreateTexture2D(&desc, nullptr, staging.put()));
        signal = std::make_shared<Signal>();
        if (!signal->event) return false;
        auto wake = signal;
        token = pool.FrameArrived([wake](const auto&, const auto&) noexcept { SetEvent(wake->event); });
        subscribed = true;
        stageName = "start";
        session.StartCapture();
        stageName = "readback";
        return true;
    }
    bool capture(std::vector<uint8_t>& dst, int sample, int64_t after, Clock::time_point captureStart,
                 double& elapsed) {
        const auto deadline = captureStart + std::chrono::milliseconds(150);
        while (Clock::now() < deadline) {
            FrameLease lease{pool.TryGetNextFrame()};
            if (!lease.frame) {
                const auto wait = std::chrono::duration_cast<std::chrono::milliseconds>(deadline - Clock::now()).count();
                if (wait <= 0) return false;
                if (WaitForSingleObject(signal->event, DWORD(wait)) != WAIT_OBJECT_0) return false;
                continue;
            }
            if (lease.frame.SystemRelativeTime().count() < after) { ++stale; continue; }
            const auto size = lease.frame.ContentSize();
            if (size.Width != w || size.Height != h) { ++layout; return false; }
            auto access = lease.frame.Surface().as<::Windows::Graphics::DirectX::Direct3D11::IDirect3DDxgiInterfaceAccess>();
            winrt::com_ptr<ID3D11Texture2D> surface;
            winrt::check_hresult(access->GetInterface(__uuidof(ID3D11Texture2D), surface.put_void()));
            D3D11_TEXTURE2D_DESC desc{}; surface->GetDesc(&desc);
            if (desc.Width != UINT(w) || desc.Height != UINT(h) || desc.Format != DXGI_FORMAT_B8G8R8A8_UNORM ||
                desc.MipLevels != 1 || desc.ArraySize != 1 || desc.SampleDesc.Count != 1) { ++layout; return false; }
            ++readbacks;
            context->CopyResource(staging.get(), surface.get());
            D3D11_MAPPED_SUBRESOURCE mapped{};
            // Diagnostic only: measure the entire driver wait, including
            // a blocking Map. Never ship this unbounded readback as a
            // production capture path. The hosted command has a timeout.
            winrt::check_hresult(context->Map(staging.get(), 0, D3D11_MAP_READ, 0, &mapped));
            bool valid = mapped.pData && mapped.RowPitch >= UINT(w) * 4;
            if (valid) rgba(dst, static_cast<const uint8_t*>(mapped.pData), w, h, mapped.RowPitch);
            context->Unmap(staging.get(), 0);
            if (!valid) { ++layout; return false; }
            const double took = Ms(Clock::now() - captureStart).count();
            if (exact(dst, w, h, sample)) { elapsed = took; return true; }
            ++wrong;
        }
        return false;
    }
    ~Wgc() {
        // Revoke callbacks before releasing the pool; the callback itself
        // owns a shared signal handle until it has returned.
        if (subscribed && pool) try { pool.FrameArrived(token); } catch (...) {}
        if (session) try { session.Close(); } catch (...) {}
        if (pool) try { pool.Close(); } catch (...) {}
    }
};

void report(const char* label, std::vector<double> v) {
    std::sort(v.begin(), v.end());
    if (v.empty()) { std::printf("WGC163 %s samples=0\n", label); return; }
    std::printf("WGC163 %s samples=%zu median_ms=%.3f p95_ms=%.3f max_ms=%.3f\n",
        label, v.size(), v[v.size() / 2], v[(v.size() * 95 + 99) / 100 - 1], v.back());
}
bool allowed() {
    const char* hosted = std::getenv("RUNNER_ENVIRONMENT");
    const char* explicitTest = std::getenv("PIGDESK_WGC_LAB");
    return hosted && std::strcmp(hosted, "github-hosted") == 0 && explicitTest && std::strcmp(explicitTest, "1") == 0;
}
int probe() {
    // No actual capture API is touched before verifying a disposable
    // runner and covering the selected native monitor with synthetic pixels.
    SetProcessDpiAwarenessContext(DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2);
    HMONITOR monitor = MonitorFromPoint(POINT{0, 0}, MONITOR_DEFAULTTOPRIMARY);
    MONITORINFO info{}; info.cbSize = sizeof(info);
    if (!monitor || !GetMonitorInfoW(monitor, &info)) { std::puts("WGC163 RESULT unavailable-no-monitor"); return 0; }
    RECT r = info.rcMonitor;
    const int w = r.right - r.left, h = r.bottom - r.top;
    if (w < 2 || h < 2 || w > 3840 || h > 3840 || int64_t(w) * h > 8294400) { std::puts("WGC163 RESULT unavailable-native-layout"); return 0; }
    std::printf("WGC163 environment=github-hosted-VM synthetic-only native=%dx%d samples=%d\n", w, h, samples);
    SyntheticWindow window; Gdi gdi;
    if (!window.open(r) || !gdi.open(r)) { std::puts("WGC163 RESULT unavailable-synthetic-desktop"); return 0; }
    std::vector<uint8_t> reference(size_t(w) * h * 4), actual(reference.size());
    std::vector<double> gdiOnly, gdiPaint, gdiDuringWgc, gdiDuringPaint, wgcContent, wgcOnly, wgcPaint;
    // First verify every pixel of the synthetic desktop with ordinary GDI.
    for (int i = 1; i <= samples; ++i) {
        const auto painted = Clock::now();
        if (!window.paint(i)) { std::puts("WGC163 RESULT unavailable-synthetic-paint"); return 0; }
        const auto start = Clock::now();
        if (!gdi.capture(reference)) { std::puts("WGC163 RESULT unavailable-gdi"); return 0; }
        const double elapsed = Ms(Clock::now() - start).count();
        if (!exact(reference, w, h, i)) { std::puts("WGC163 RESULT unavailable-desktop-not-covered"); return 0; }
        gdiOnly.push_back(elapsed);
        gdiPaint.push_back(Ms(start - painted).count() + elapsed);
    }
    report("gdi-only-after-present", gdiOnly);
    report("gdi-only-paint-to-pixels", gdiPaint);
    Wgc wgc;
    try {
        if (!wgc.open(monitor, w, h)) { std::printf("WGC163 RESULT unavailable stage=%s\n", wgc.stageName); return 0; }
        int failures = 0, gdiMismatch = 0, visibleCursorSamples = 0;
        int sample = samples + 1;
        // Interleave fresh GDI and WGC full-screen edits under the same
        // live WGC session. A parity failure is not counted or hidden.
        for (int i = 0; i < samples; ++i) {
            for (int j = 0; j < 2; ++j, ++sample) {
                const bool useWgc = (i + j) % 2 == 1;
                const auto painted = Clock::now();
                const int64_t after = qpc100ns();
                if (after < 0 || !window.paint(sample)) { std::puts("WGC163 RESULT unavailable-presentation"); return 0; }
                const auto start = Clock::now();
                if (!useWgc) {
                    if (!gdi.capture(reference)) { ++failures; continue; }
                    const double elapsed = Ms(Clock::now() - start).count();
                    if (!exact(reference, w, h, sample)) { ++gdiMismatch; continue; }
                    gdiDuringWgc.push_back(elapsed);
                    gdiDuringPaint.push_back(Ms(start - painted).count() + elapsed);
                } else {
                    if (window.visibleCursor) ++visibleCursorSamples;
                    double elapsed = 0;
                    if (!wgc.capture(actual, sample, after, start, elapsed)) { ++failures; continue; }
                    wgcContent.push_back(elapsed);
                    if (!gdi.capture(reference) || actual != reference) { ++gdiMismatch; continue; }
                    wgcOnly.push_back(elapsed);
                    wgcPaint.push_back(Ms(start - painted).count() + elapsed);
                }
            }
        }
        report("gdi-under-wgc-after-present", gdiDuringWgc);
        report("gdi-under-wgc-paint-to-pixels", gdiDuringPaint);
        report("wgc-synthetic-pattern-only-after-present", wgcContent);
        report("wgc-gdi-parity-after-present", wgcOnly);
        report("wgc-gdi-parity-paint-to-pixels", wgcPaint);
        bool all = failures == 0 && gdiMismatch == 0 && wgcOnly.size() == samples && gdiDuringWgc.size() == samples;
        std::printf("WGC163 RESULT %s failures=%d gdi_mismatch=%d stale_discarded=%d wrong_discarded=%d layout_rejected=%d readbacks=%d cursor_disabled=true visible_cursor_samples=%d border_unchanged=true\n",
            all ? "synthetic-pixel-parity" : "not-equivalent", failures, gdiMismatch, wgc.stale, wgc.wrong, wgc.layout, wgc.readbacks, visibleCursorSamples);
    } catch (const winrt::hresult_error& err) {
        // A denied or unsupported API is a diagnostic result, never a
        // reason to change capture policy or force a less safe fallback.
        std::printf("WGC163 RESULT unavailable stage=%s hresult=0x%08x\n", wgc.stageName, unsigned(int32_t(err.code())));
    }
    return 0;
}
}

int main() {
    if (!allowed()) { std::puts("WGC163 RESULT skipped-not-authorized-hosted-lab"); return 0; }
    try {
        winrt::init_apartment(winrt::apartment_type::multi_threaded);
        int result = probe();
        winrt::uninit_apartment();
        return result;
    } catch (const winrt::hresult_error& err) {
        std::printf("WGC163 RESULT unavailable hresult=0x%08x\n", unsigned(int32_t(err.code())));
    } catch (...) { std::puts("WGC163 RESULT unavailable-native-error"); }
    return 0;
}
