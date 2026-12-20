// Synthetic D3D11 readback only. No desktop access, capture permissions,
// user pixels or network. Non-software hosted adapters may still be VMs;
// WARP is reported separately as software, never hardware evidence.
#include <windows.h>
#include <d3d11.h>
#include <dxgi1_2.h>
#include <wrl/client.h>
#include <algorithm>
#include <array>
#include <chrono>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <vector>

using Microsoft::WRL::ComPtr;
using Clock = std::chrono::steady_clock;
using Ms = std::chrono::duration<double,std::milli>;

namespace {
constexpr UINT width=1920, height=1080, pitch=width*4;
constexpr size_t bytes=size_t(pitch)*height;
constexpr int warmup=4, samples=40, queuedCopies=6;
constexpr auto budget=std::chrono::milliseconds(1);
constexpr auto drainBudget=std::chrono::milliseconds(250);

enum Method { FlushFirst, TryMapFirst };
const char* names[]={"flush-first","try-map-first"};
const char* loadNames[]={"calm","queued-copies"};
double since(Clock::time_point t){return Ms(Clock::now()-t).count();}
bool envIs(const char* key,const char* value) {
    char buf[64]{};
    const DWORD n=GetEnvironmentVariableA(key,buf,DWORD(sizeof(buf)));
    return n!=0 && n<sizeof(buf) && std::strcmp(buf,value)==0;
}

struct Textures {
    std::array<std::vector<uint8_t>,2> bgra, rgba;
    std::array<ComPtr<ID3D11Texture2D>,2> source;
    std::array<ComPtr<ID3D11Texture2D>,queuedCopies> scratch;
    ComPtr<ID3D11Texture2D> stage;
    std::vector<uint8_t> actual;
    bool create(ID3D11Device* device) {
        actual.resize(bytes);
        D3D11_TEXTURE2D_DESC d{};
        d.Width=width; d.Height=height; d.MipLevels=1; d.ArraySize=1;
        d.Format=DXGI_FORMAT_B8G8R8A8_UNORM; d.SampleDesc.Count=1;
        d.Usage=D3D11_USAGE_DEFAULT;
        for (unsigned f=0;f<2;++f) {
            bgra[f].resize(bytes); rgba[f].resize(bytes);
            for (UINT y=0;y<height;++y) for (UINT x=0;x<width;++x) {
                const size_t i=size_t(y)*pitch+size_t(x)*4;
                // Every channel differs between successive frames, with
                // irregular tiles covering all rows to expose stale/padded data.
                const uint8_t b=uint8_t(17+x*19+y*3+f*127);
                const uint8_t g=uint8_t(89+x*5+y*43+f*73);
                const uint8_t r=uint8_t(51+(x/31)*37+y*13+f*191);
                bgra[f][i]=b; bgra[f][i+1]=g; bgra[f][i+2]=r; bgra[f][i+3]=255;
                rgba[f][i]=r; rgba[f][i+1]=g; rgba[f][i+2]=b; rgba[f][i+3]=255;
            }
            D3D11_SUBRESOURCE_DATA initial{};
            initial.pSysMem=bgra[f].data(); initial.SysMemPitch=pitch;
            if(FAILED(device->CreateTexture2D(&d,&initial,source[f].GetAddressOf()))) return false;
        }
        for(auto& texture:scratch)
            if(FAILED(device->CreateTexture2D(&d,nullptr,texture.GetAddressOf()))) return false;
        d.Usage=D3D11_USAGE_STAGING;
        d.CPUAccessFlags=D3D11_CPU_ACCESS_READ;
        return SUCCEEDED(device->CreateTexture2D(&d,nullptr,stage.GetAddressOf()));
    }
};

struct Result {
    double copy=0,flush=0,map=0,readback=0,rgba=0,total=0,drain=0;
    bool exact=false, timeout=false,error=false, skipFlush=false, firstBusy=false;
    unsigned polls=0;
    HRESULT hr=S_OK;
};

// This counter owns one staging mapping at a time, including when a
// timed-out image is discarded. A successful Map is always Unmap'd.
struct Readback {
    ID3D11DeviceContext* context;
    ID3D11Texture2D* staging;
    bool held=false, pending=false;
    unsigned maps=0,unmaps=0,drainMaps=0,ownershipErrors=0;

    HRESULT map(D3D11_MAPPED_SUBRESOURCE& out) {
        if (held) { ++ownershipErrors; return E_UNEXPECTED; }
        const HRESULT hr=context->Map(staging,0,D3D11_MAP_READ,D3D11_MAP_FLAG_DO_NOT_WAIT,&out);
        if(SUCCEEDED(hr)) { held=true; ++maps; }
        return hr;
    }
    void unmap() {
        if(!held){ ++ownershipErrors; return; }
        context->Unmap(staging,0); held=false; ++unmaps;
    }
    void drain(Result& result) {
        if(!pending) return;
        // Never queue another frame into an in-flight staging texture.
        // Poll old completion outside the measured candidate interval,
        // then discard the old pixels entirely, as production does.
        const auto begin=Clock::now();
        D3D11_MAPPED_SUBRESOURCE mapped{};
        for(;;) {
            const HRESULT hr=map(mapped);
            if(SUCCEEDED(hr)){
                ++drainMaps; unmap(); pending=false; break;
            }
            if(hr!=DXGI_ERROR_WAS_STILL_DRAWING || Clock::now()-begin>=drainBudget){
                result.error=true; result.hr=hr; break;
            }
            Sleep(1);
        }
        result.drain=since(begin);
    }
    Result read(Textures& t,Method method,bool busy,unsigned frame){
        Result out;
        if(held||pending){ ++ownershipErrors; out.error=true; out.hr=E_UNEXPECTED; return out; }
        // Queue a fixed amount of unrelated texture copying, before the
        // measured frame copy; no artificial sleeps or GPU shader stress.
        if(busy) for(unsigned i=0;i<unsigned(queuedCopies);++i)
            context->CopyResource(t.scratch[i].Get(),t.source[(frame+i)&1].Get());

        const auto start=Clock::now();
        context->CopyResource(staging,t.source[frame].Get());
        pending=true;
        out.copy=since(start);
        const auto submitted=Clock::now();
        auto flush=[&] {
            const auto before=Clock::now(); context->Flush(); out.flush+=since(before);
        };
        D3D11_MAPPED_SUBRESOURCE mapped{};
        auto attempt=[&] {
            const auto before=Clock::now();
            const HRESULT hr=map(mapped);
            out.map+=since(before); ++out.polls; return hr;
        };
        HRESULT hr;
        if(method==TryMapFirst){
            hr=attempt();
            out.firstBusy=hr==DXGI_ERROR_WAS_STILL_DRAWING;
            if(SUCCEEDED(hr)) out.skipFlush=true;
            else if(out.firstBusy){ flush(); hr=attempt(); }
        }else{
            // This is the existing production order.
            flush(); hr=attempt();
            out.firstBusy=hr==DXGI_ERROR_WAS_STILL_DRAWING;
        }
        // The 1 ms policy bounds retries, not driver-call latency.
        // The first post-Flush Map is always attempted, as in production.
        while(hr==DXGI_ERROR_WAS_STILL_DRAWING && Clock::now()-submitted<budget)
            hr=attempt();
        out.readback=since(submitted);

        if(hr==DXGI_ERROR_WAS_STILL_DRAWING){
            out.timeout=true; out.hr=hr; out.total=since(start);
            drain(out); return out;
        }
        if(FAILED(hr)){
            out.error=true; out.hr=hr; out.total=since(start);
            // The caller stops this adapter after a driver failure.
            return out;
        }
        // This capture must own a newly completed map, never the older
        // abandoned readback. Convert to RGBA and respect GPU row pitch,
        // including padding. The synthetic input is opaque; preserve its
        // actual alpha here so the test also checks every uploaded alpha
        // byte rather than masking a bad copy by forcing it to 255.
        pending=false;
        const auto convert=Clock::now();
        const auto* input=static_cast<const uint8_t*>(mapped.pData);
        if(input && mapped.RowPitch>=pitch){
            for(UINT y=0;y<height;++y){
                const auto* src=input+size_t(y)*mapped.RowPitch;
                auto* dst=t.actual.data()+size_t(y)*pitch;
                for(UINT x=0;x<width;++x){
                    dst[x*4]=src[x*4+2]; dst[x*4+1]=src[x*4+1];
                    dst[x*4+2]=src[x*4]; dst[x*4+3]=src[x*4+3];
                }
            }
        }else{ out.error=true; out.hr=E_UNEXPECTED; }
        unmap(); out.rgba=since(convert);
        out.total=since(start);
        // Exclude the test-only full comparison from the timing.
        out.exact=!out.error && t.actual==t.rgba[frame];
        return out;
    }
};

using Dist=std::vector<double>;
void dist(const char* label,Dist values) {
    if(values.empty()) { std::printf(" %s=NA",label); return; }
    std::sort(values.begin(),values.end());
    const size_t n=values.size();
    const double median=n%2?values[n/2]:(values[n/2-1]+values[n/2])/2.;
    std::printf(" %s_p50_p95_max=%.3f/%.3f/%.3f",label,median,values[(n*95+99)/100-1],values.back());
}
void report(const char* adapter,const char* load,const char* method,const std::vector<Result>& values) {
    unsigned exact=0,mismatch=0,timeouts=0,errors=0,noFlush=0,firstBusy=0,overBudget=0;
    Dist copy,flush,map,readback,rgba,all,successful,drain,polls;
    for(const auto& v:values){
        exact+=v.exact?1u:0u; timeouts+=v.timeout?1u:0u; errors+=v.error?1u:0u;
        mismatch+=(!v.timeout&&!v.error&&!v.exact)?1u:0u;
        noFlush+=v.skipFlush?1u:0u; firstBusy+=v.firstBusy?1u:0u;
        overBudget+=(v.readback>1.)?1u:0u;
        copy.push_back(v.copy); flush.push_back(v.flush); map.push_back(v.map);
        all.push_back(v.total); readback.push_back(v.readback); polls.push_back(double(v.polls));
        if(v.exact){successful.push_back(v.total); rgba.push_back(v.rgba);}
        if(v.timeout) drain.push_back(v.drain);
    }
    std::printf("DXGI_READBACK163 adapter=%s load=%s method=%s frames=%zu exact=%u mismatch=%u timeout=%u errors=%u skip_flush=%u first_busy=%u readback_over_1ms=%u",
        adapter,load,method,values.size(),exact,mismatch,timeouts,errors,noFlush,firstBusy,overBudget);
    dist("copy_ms",copy); dist("flush_ms",flush); dist("map_ms",map); dist("rgba_unmap_ms",rgba);
    dist("readback_ms",readback); dist("polls",polls);
    dist("all_total_ms",all); dist("exact_total_ms",successful); dist("discard_drain_ms",drain);
    std::printf("\n");
}

bool run(ID3D11Device* device,ID3D11DeviceContext* context,const char* adapter) {
    Textures textures;
    if(!textures.create(device)){
        std::printf("DXGI_READBACK163 adapter=%s unavailable=synthetic_texture_setup\n",adapter);
        return false;
    }
    Readback path{context,textures.stage.Get()};
    bool ok=true, coverage=true;
    unsigned sequence=0;
    for(unsigned load=0;load<2;++load){
        std::array<std::vector<Result>,2> values;
        bool fatal=false;
        for(int i=0;i<warmup+samples&&!fatal;++i){
            // Alternate both A/B order and source every frame; staleness
            // cannot silently pass when the previous copy is read back.
            for(int j=0;j<2;++j){
                const Method method=Method((i+j)&1);
                const unsigned frame=sequence++&1;
                const Result v=path.read(textures,method,load!=0,frame);
                if(i>=warmup) values[method].push_back(v);
                if(v.error||(!v.timeout&&!v.exact)){
                    std::printf("DXGI_READBACK163 adapter=%s load=%s method=%s failure=%s hr=0x%08lX\n",
                        adapter,loadNames[load],names[method],v.error?"driver_or_ownership":"pixel_mismatch",static_cast<unsigned long>(v.hr));
                    fatal=true; ok=false; break;
                }
            }
        }
        for(unsigned method=0;method<2;++method){
            report(adapter,loadNames[load],names[method],values[method]);
            if(std::none_of(values[method].begin(),values[method].end(),[](const Result& r){return r.exact;}))coverage=false;
        }
        if(fatal)break;
    }
    if(path.held||path.pending||path.maps!=path.unmaps||path.ownershipErrors!=0) ok=false;
    std::printf("DXGI_READBACK163 adapter=%s ownership_maps=%u unmaps=%u discard_maps=%u ownership_errors=%u held=%u pending=%u result=%s\n",
        adapter,path.maps,path.unmaps,path.drainMaps,path.ownershipErrors,path.held?1u:0u,path.pending?1u:0u,!ok?"failed":coverage?"consistent-synthetic":"insufficient-exact-coverage");
    // ClearState/Flush after samples only; release staging and immutable
    // inputs normally. No production capture path was touched.
    if(path.held)path.unmap();
    context->ClearState(); context->Flush();
    return ok;
}

bool hardware(ComPtr<ID3D11Device>& device,ComPtr<ID3D11DeviceContext>& context) {
    ComPtr<IDXGIFactory1> factory;
    if(FAILED(CreateDXGIFactory1(__uuidof(IDXGIFactory1),reinterpret_cast<void**>(factory.GetAddressOf())))) return false;
    for(UINT i=0;;++i){
        ComPtr<IDXGIAdapter1> adapter;
        const HRESULT hr=factory->EnumAdapters1(i,adapter.GetAddressOf());
        if(hr==DXGI_ERROR_NOT_FOUND) break;
        if(FAILED(hr)) return false;
        DXGI_ADAPTER_DESC1 d{};
        if(FAILED(adapter->GetDesc1(&d)) || (d.Flags&DXGI_ADAPTER_FLAG_SOFTWARE))continue;
        if(SUCCEEDED(D3D11CreateDevice(adapter.Get(),D3D_DRIVER_TYPE_UNKNOWN,nullptr,D3D11_CREATE_DEVICE_BGRA_SUPPORT,
                      nullptr,0,D3D11_SDK_VERSION,device.GetAddressOf(),nullptr,context.GetAddressOf()))) return true;
        device.Reset(); context.Reset();
    }
    return false;
}
} // namespace

int main(int argc,char** argv){
    if(!envIs("RUNNER_ENVIRONMENT","github-hosted") || !envIs("PIGDESK_DXGI_LAB","1")){
        std::puts("DXGI_READBACK163 skipped=hosted_opt_in_required"); return 0;
    }
    bool warp=false;
    for(int i=1;i<argc;++i){
        if(std::strcmp(argv[i],"--warp")==0)warp=true;
        else{std::puts("unknown option (only --warp supported)");return 2;}
    }
    std::printf("DXGI_READBACK163 synthetic_only=%ux%u warmup_per_method=%d samples_per_method=%d queued_copies=%d physical_gpu_unverified=true\n",
        width,height,warmup,samples,queuedCopies);
    ComPtr<ID3D11Device> device;
    ComPtr<ID3D11DeviceContext> context;
    bool ok=true;
    if(hardware(device,context)){
        std::puts("DXGI_READBACK163 adapter=hosted-non-software reported_by_dxgi=true may_be_virtual=true");
        ok=run(device.Get(),context.Get(),"hosted-non-software");
    }else{
        std::puts("DXGI_READBACK163 adapter=hosted-non-software skipped=no_eligible_d3d11_adapter");
    }
    // An explicit WARP control is purely software. It is reported and
    // analyzed separately; it cannot establish hosted/real GPU performance.
    if(warp){
        context.Reset(); device.Reset();
        if(SUCCEEDED(D3D11CreateDevice(nullptr,D3D_DRIVER_TYPE_WARP,nullptr,D3D11_CREATE_DEVICE_BGRA_SUPPORT,
                       nullptr,0,D3D11_SDK_VERSION,device.GetAddressOf(),nullptr,context.GetAddressOf())))
            ok=run(device.Get(),context.Get(),"warp-software")&&ok;
        else std::puts("DXGI_READBACK163 adapter=warp-software skipped=unavailable");
    }
    return ok?0:1;
}
