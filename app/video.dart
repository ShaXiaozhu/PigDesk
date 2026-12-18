part of 'main.dart';

typedef _WinDecode=int Function(Pointer<Uint8>,int,int,int,Pointer<Uint8>);
class _Accelerator {
  static const channel=MethodChannel('pigdesk/video');
  late final _WinDecode win=DynamicLibrary.executable().lookupFunction<Int32 Function(Pointer<Uint8>,Int32,Int32,Int32,Pointer<Uint8>),_WinDecode>('PigDecode');
  int width=0,height=0,empty=0,last=0;
  int? id;
  bool running=false,visible=false;
  void close(){
    if(!running)return;
    running=false;visible=false;empty=last=0;id=null;
    if(Platform.isAndroid){channel.invokeMethod('stop');}else{try{win(nullptr,0,0,0,nullptr);}catch(_){}}
  }
  Future<ui.Image?> decode(Uint8List data,int w,int h)async{
    if(!validSize(w,h)||w.isOdd||h.isOdd)throw FormatException('size');
    if(w!=width||h!=height){close();width=w;height=h;}
    running=true;
    if(Platform.isAndroid){
      id??=await channel.invokeMethod<int>('start',{'width':w,'height':h});
      if(!running||id==null||id!<0)throw StateError('codec');
      final count=await channel.invokeMethod<int>('frame',data)??-1;
      if(count<0)throw StateError('decode');
      if(count!=last){visible=true;empty=0;last=count;}
      else if(++empty>12){throw StateError('timeout');}
      return null;
    }
    final src=malloc<Uint8>(data.length),dst=malloc<Uint8>(w*h*4);
    try{
      src.asTypedList(data.length).setAll(0,data);
      final result=win(src,data.length,w,h,dst);
      if(result==0 && ++empty<=12)return null;
      if(result!=1)throw StateError('DXVA');
      final completer=Completer<ui.Image>();
      final raw=Uint8List.fromList(dst.asTypedList(w*h*4));
      ui.decodeImageFromPixels(raw,w,h,ui.PixelFormat.rgba8888,completer.complete);
      empty=0;visible=true;
      return await completer.future;
    }finally{malloc.free(src);malloc.free(dst);}
  }
}
bool validSize(int w,int h)=>w>=2&&h>=2&&w<=3840&&h<=3840&&w*h<=8294400;
bool validProfile(int w,int h,int fps)=>validSize(w,h)&&w>=320&&h>=180&&fps>=1&&fps<=60;

class _SessionConfig{
  int w=1920,h=1080,fps=30,screen=0;
  bool custom=false,hide=false,hardware=false;
  double speed=1;
  List<String> displays=[];
  int width=0,height=0;
  bool readLayout(Uint8List data){
    if(data.length<12||data[0]>16||data[1]>=data[0]||data.length!=8+4*data[0])return false;
    final b=ByteData.sublistView(data);
    width=b.getUint16(2);height=b.getUint16(4);
    if(!validSize(width,height))return false;
    screen=data[1];
    displays=[for(int i=8;i<data.length;i+=4)'${1+(i-8)~/4} · ${b.getUint16(i)}×${b.getUint16(i+2)}'];
    return true;
  }
}
