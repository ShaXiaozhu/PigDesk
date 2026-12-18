part of 'main.dart';

// Single-stream MJPEG AVI. Preserve original JPEGs without an extra encode.
Uint8List makeClip(List<Uint8List> frames,int w,int h,int elapsed){
  if(frames.isEmpty||!validSize(w,h))throw ArgumentError();
  final us=(elapsed*1000/frames.length).round().clamp(16667,1000000).toInt();
  final n=frames.length;
  final size=frames.fold<int>(0,(s,f)=>s+8+f.length+(f.length&1));
  final bytes=Uint8List(224+size+8+16*n);
  final b=ByteData.sublistView(bytes);
  int p=0;
  void t(String v){bytes.setRange(p,p+4,v.codeUnits);p+=4;}
  void u(int v){b.setUint32(p,v,Endian.little);p+=4;}
  void small(int v){b.setUint16(p,v,Endian.little);p+=2;}
  t('RIFF');u(bytes.length-8);t('AVI ');
  t('LIST');u(192);t('hdrl');
  t('avih');u(56);u(us);u(0);u(0);u(16);u(n);u(0);u(1);u(0);u(w);u(h);p+=16;
  t('LIST');u(116);t('strl');
  t('strh');u(56);t('vids');t('MJPG');u(0);u(0);u(0);u(us);u(1000000);
  u(0);u(n);u(0);u(0xffffffff);u(0);u(0);small(w);small(h);
  t('strf');u(40);u(40);u(w);u(h);small(1);small(24);t('MJPG');u(w*h*3);p+=16;
  t('LIST');u(4+size);t('movi');
  for(final f in frames){
    t('00dc');u(f.length);bytes.setRange(p,p+f.length,f);p+=f.length+(f.length&1);
  }
  t('idx1');u(16*n);
  int offset=4;
  for(final f in frames){
    t('00dc');u(16);u(offset);u(f.length);offset+=8+f.length+(f.length&1);
  }
  assert(p==bytes.length);
  return bytes;
}

class _Clip{
  final frames=<Uint8List>[];
  final watch=Stopwatch()..start();
  int w=0,h=0,size=0;
  bool add(Uint8List frame,int width,int height){
    if(frames.isEmpty){w=width;h=height;}
    if(w!=width||h!=height||size+frame.length>32*1024*1024||watch.elapsed.inSeconds>=120)return false;
    frames.add(frame);size+=frame.length;
    return true;
  }
}
