part of 'main.dart';

Uint8List _derive(String password,List<int> salt) {
  final bridge = _bridge!;
  final p=password.toNativeUtf8(), s=base64Encode(salt).toNativeUtf8();
  try {
    final r=bridge.derive(p,s);
    if(r==nullptr) throw StateError('derive');
    try{return base64Decode(r.toDartString());} finally{bridge.free(r);}
  } finally {malloc.free(p);malloc.free(s);}
}

Future<void> _setPassword(BuildContext context) async {
  String value='';
  final ok=await showDialog<bool>(context:context,builder:(c)=>StatefulBuilder(builder:(c,update)=>AlertDialog(
    title:Text(Msg.localPassword.text),scrollable:true,
    content:TextField(obscureText:true,autocorrect:false,enableSuggestions:false,maxLength:128,
      decoration:InputDecoration(helperText:Msg.passwordHint.text),onChanged:(v)=>update(()=>value=v)),
    actions:[TextButton(onPressed:()=>Navigator.pop(c),child:Text(Msg.cancel.text)),
      FilledButton(onPressed:value.trim().length<10?null:()=>Navigator.pop(c,true),child:Text(Msg.save.text))])));
  if(ok!=true)return;
  try{
    final rng=Random.secure();
    final salt=List.generate(16,(_)=>rng.nextInt(256));
    final encoded=base64Encode([...salt,..._derive(value,salt)]);
    final consent=File('${(await _root()).path}/account-access');
    if(await consent.exists())await consent.delete();
    await _credential('save','desktop:host',secret:encoded);
    _vaultFailed=false;
    _bridge!.setKey(encoded);
    if(context.mounted)ScaffoldMessenger.of(context).showSnackBar(SnackBar(content:Text(Msg.passwordChanged.text)));
  }catch(_){
    if(context.mounted)ScaffoldMessenger.of(context).showSnackBar(SnackBar(content:Text(Msg.saveError.text)));
  }
}

bool completeJpegAhead(Uint8List bytes,int start){
  if(start<0||bytes.length-start<8||bytes[start]!=0)return false;
  final n=ByteData.sublistView(bytes).getUint32(start);
  return n>=4&&n<=bytes.length-start-4&&bytes[start+4]==255&&bytes[start+5]==216
    &&bytes[start+2+n]==255&&bytes[start+3+n]==217;
}
// Wait for a complete, uncached frame before reducing the next interval.
int relayTrialPause(int ms,int bytes,{int first=0}){
  if(ms<=0||bytes<=0||bytes>256*1024)return 4000;
  // When a small frame completes promptly after a long first-block
  // wait, pace the next idle probe by its tail. Retain the host guard
  // and conservative spacing on large, congested or invalid samples.
  final tail=ms-first;
  if(first>=300&&first<=ms&&ms<=1500&&bytes<=128*1024&&tail<=150){
    return max(1000,tail*8);
  }
  return min(4000,max(1000,ms*4));
}

// An elapsed timer while local decoding, painting, or backgrounded is
// not an incomplete receive-path stall. Allow at most one second of
// non-receive work within the 18s route-ticket timeout, and require an
// active receive wait when it expires. No measured latency is inferred.
bool relayReceiveStall({required bool complete,required bool waiting,required int wireWaitUs,required bool foreground})=>
    foreground&&!complete&&waiting&&wireWaitUs>=17000000;

// A 60–100ms public relay could remain below the old large-stall
// trigger indefinitely. Request a normal idle/cooldown-limited compare
// only after four fresh, complete, submitted frames with a meaningful
// network portion. This is not a physical screen-latency measurement.
class RelayTargetWatch {
  int _count=0,_last=-1;
  void reset(){_count=0;_last=-1;}
  bool note(int now,int first,int received,int submitted){
    if(first<25||received<45||received<first||submitted<received||submitted<=50){reset();return false;}
    if(_last<0||now<_last||now-_last>15000)_count=0;
    _last=now;
    if(++_count<4)return false;
    reset();return true;
  }
}

class RelayStrips {
  final _decoded=<int,ui.Image>{};
  int _pixels=0;
  void _remove(int slot){
    final old=_decoded.remove(slot);
    if(old!=null){_pixels-=old.width*old.height;old.dispose();}
  }
  void remember(int slot,ui.Image image){
    if(_slots[slot]==null)return;
    final area=image.width*image.height;
    const budget=4*1024*1024;
    if(area>budget)return;
    _remove(slot);
    while(_pixels+area>budget){_remove(_decoded.keys.first);}
    _decoded[slot]=image.clone();
    _pixels+=area;
  }
  ui.Image? restore(int slot)=>_decoded[slot]?.clone();
  void dispose(){
    for(final image in _decoded.values){image.dispose();}
    _decoded.clear();_pixels=0;
  }
  final _slots=List<Uint8List?>.filled(24,null);
  (int,Uint8List) read(Uint8List packet){
    if(packet.isEmpty||packet.length>131074||packet[0]>=_slots.length)throw const FormatException('strip index');
    final i=packet[0];
    if(packet.length!=1){
      if(packet.length<130||!const [12,13,20].contains(packet[1]))throw const FormatException('strip envelope');
      _remove(i);
      _slots[i]=Uint8List.fromList(Uint8List.sublistView(packet,1));
    }
    final stored=_slots[i];
    if(stored==null)throw const FormatException('unknown strip');
    return (stored[0],Uint8List.sublistView(stored,1));
  }
}

class _BoundedInflate implements Sink<List<int>>{
  _BoundedInflate(int length):bytes=Uint8List(length);
  final Uint8List bytes;
  int used=0;
  @override void add(List<int> chunk){
    if(chunk.length>bytes.length-used)throw const FormatException('excess relay data');
    bytes.setRange(used,used+chunk.length,chunk);
    used+=chunk.length;
  }
  @override void close(){
    if(used!=bytes.length)throw const FormatException('short relay data');
  }
}

(int,Uint8List) unpackRelay(Uint8List data){
  if(data.length<10)throw const FormatException('relay header');
  final kind=data[0],length=ByteData.sublistView(data).getUint32(0)&0xffffff;
  if(!const [8,9,11,12].contains(kind)||length<3072||length>2097152||data.length>=length){
    throw const FormatException('relay size');
  }
  final out=_BoundedInflate(length);
  final decoder=ZLibDecoder().startChunkedConversion(out);
  decoder.add(Uint8List.sublistView(data,4));
  decoder.close();
  if(out.used!=length)throw const FormatException('incomplete relay data');
  return (kind,out.bytes);
}

// Emit one progress report at the first crossing of 55%. The ordinary
// completion ACK still follows the final validated and decoded band.
int bandProgress(int before,int after,int height,int bytes){
  if(before*100>=height*55||after*100<height*55||after>=height||bytes<20480||bytes>384*1024)return 0;
  return bytes~/2048;
}

// Additional progress on a legacy-safe PNG prelude. Never use a
// truncated long interval as evidence of a fast transfer.
int timedBandProgress(int before,int after,int height,int bytes,int elapsedUs){
  if(after==0||after>=height||bytes<8192||bytes>384*1024||elapsedUs<=0||elapsedUs>240000)return 0;
  final early=before*5<height*2&&after*5>=height*2&&bytes>=16384;
  final compact=before*100<height*65&&after*100>=height*65&&bytes>=8192&&bytes<49152;
  // At high RTT, the 40% sample may leave too much unsent data and
  // the untimed 55% sample can expire in transit. Give the existing
  // single-use credit gate one more measured, bounded tail observation.
  final tail=before*5<height*4&&after*5>=height*4&&bytes>=49152&&elapsedUs<=160000;
  if(!early&&!compact&&!tail)return 0;
  return (bytes~/2048)<<8|((elapsedUs+3999)~/4000);
}

// A window near the bottom may contribute most of a compact frame
// after the 65% report. Only report a second measured sample if at
// least two new units arrived. The sender still gates on full size,
// remaining bytes, queue health and at most one non-retiring credit.
int compactTailProgress(int before,int after,int height,int bytes,int elapsedUs,int priorUnits){
  if(before*5>=height*4||after*5<height*4||after>=height||
     bytes<16384||bytes>=49152||elapsedUs<=0||elapsedUs>120000)return 0;
  final units=bytes~/2048;
  if(units<priorUnits+2)return 0;
  return (units<<8)|((elapsedUs+3999)~/4000);
}

int nextBandRow(int expected,int y,int width,int height,int w,int h){
  if(expected!=y||w!=width||h<2||y+h>height||y%16!=0||
      y+h<height&&(h<(y==0?48:96)||h%16!=0))throw const FormatException('band order');
  return y+h==height?0:y+h;
}

int reusedBandRow(ByteData marker,int expected,int w,int h,bool available){
  if(!available||marker.lengthInBytes!=4)throw const FormatException('missing band reference');
  return nextBandRow(expected,marker.getUint16(0),w,h,w,marker.getUint16(2));
}

// Decode a consecutive run of fresh RGB bands directly into one bounded
// surface, including runs after a PNG/JPEG or cached band. The reference
// is not changed until the whole frame is valid. Only the rows belonging
// to this run are uploaded when another strip codec interrupts it.
class RelayRgbaFrame {
  RelayRgbaFrame(this.width,this.height,{this.startRow=0}):rows=startRow{
    if(!validSize(width,height)||startRow<0||startRow>height-2)throw const FormatException('RGB surface');
    _pixels=malloc<Uint8>(width*(height-startRow)*4);
  }
  final int width,height,startRow;
  Pointer<Uint8>? _pixels;
  int rows;
  void append(int y,int h,void Function(Pointer<Uint8>,int) decode){
    final pixels=_pixels;
    if(pixels==null||y!=rows||h<2||h>height-y)throw const FormatException('RGB surface order');
    decode(pixels.elementAt((y-startRow)*width*4),h*width*4);
    rows+=h;
  }
  Future<ui.Image> image()async{
    final pixels=_pixels;
    final count=rows-startRow;
    if(pixels==null||count<2)throw const FormatException('empty RGB surface');
    final done=Completer<ui.Image>();
    ui.decodeImageFromPixels(pixels.asTypedList(count*width*4),width,count,ui.PixelFormat.rgba8888,done.complete);
    return await done.future;
  }
  void dispose(){
    final pixels=_pixels;
    _pixels=null;
    if(pixels!=null)malloc.free(pixels);
  }
}

typedef RelayPacket=({int kind,Uint8List data,int headerUs,int receivedUs});
typedef _PacketOutcome=({RelayPacket? packet,Object? error,StackTrace? stack});

// One read-ahead packet at most. While an image is uploaded asynchronously,
// collect the next packet from the paused socket stream; only the session
// loop can apply it, in order, and grant credit. A prefetched error is held
// until that packet is consumed, rather than escaping as an unhandled Future.
class RelayPacketReader {
  final StreamIterator<Uint8List> it;
  Uint8List _chunk=Uint8List(0);
  int _offset=0;
  Future<_PacketOutcome>? _ahead;
  bool _reading=false,_closed=false;
  // Only an immediately following, fully buffered independent JPEG may
  // supersede a frame. Do not consume or skip patches or AVC references.
  bool get hasFullJpeg=>!_reading&&_ahead==null&&completeJpegAhead(_chunk,_offset);
  RelayPacketReader(Stream<Uint8List> stream):it=StreamIterator(stream);
  // Raw reads are used only for the serialized authentication handshake.
  Future<Uint8List> take(int n)async{
    if(_closed||_reading||_ahead!=null)throw StateError('reader busy');
    _reading=true;
    try{return await _take(n);}finally{_reading=false;}
  }
  // Socket chunks are owned by the stream and already used as views
  // when buffered. Reuse that ownership when a complete field arrives
  // in the next chunk as well; a read-ahead replacement of _chunk does
  // not invalidate a previously returned typed-data view.
  Uint8List? _buffered(int n){
    if(_closed)throw StateError('closed');
    if(n>_chunk.length-_offset)return null;
    final start=_offset;_offset+=n;
    return Uint8List.sublistView(_chunk,start,_offset);
  }
  Future<Uint8List> _take(int n)async{
    final available=_buffered(n);
    if(available!=null)return available;
    // Do not allocate a packet-sized buffer before receiving its first
    // byte. A header or body starting at a socket chunk boundary may fit
    // entirely in the next chunk. Only truly fragmented fields copy.
    Uint8List? bytes;
    int i=0;
    while(i<n){
      if(_offset==_chunk.length){
        if(!await it.moveNext()||_closed)throw StateError('closed');
        _chunk=it.current;_offset=0;
      }
      final size=min(n-i,_chunk.length-_offset);
      if(size==0)continue;
      if(i==0&&size==n)return _buffered(n)!;
      bytes??=Uint8List(n);
      bytes.setRange(i,i+size,_chunk,_offset);
      i+=size;_offset+=size;
    }
    return bytes!;
  }
  Future<RelayPacket> _packet(void Function(int,int) validate,int Function() now)async{
    // Avoid yielding the reader for fields that are already present in
    // the current socket chunk. Header/body timing is taken at the same
    // validation and full-receive boundaries as before.
    final header=ByteData.sublistView(_buffered(4)??await _take(4)).getUint32(0);
    final kind=header>>24,length=header&0xffffff;
    // Validate the declared length before allocating or reading its body.
    validate(kind,length);
    final headerUs=now();
    final data=_buffered(length)??await _take(length);
    return (kind:kind,data:data,headerUs:headerUs,receivedUs:now());
  }
  Future<_PacketOutcome> _capture(void Function(int,int) validate,int Function() now)async{
    try{return (packet:await _packet(validate,now),error:null,stack:null);}
    catch(e,s){return (packet:null,error:e,stack:s);}
  }
  void prefetch(void Function(int,int) validate,int Function() now){
    if(_closed||_reading||_ahead!=null)return;
    _ahead=_capture(validate,now);
  }
  Future<RelayPacket> packet(void Function(int,int) validate,int Function() now)async{
    if(_closed||_reading)throw StateError('reader busy');
    _reading=true;
    try{
      final pending=_ahead;
      if(pending==null){
        final packet=await _packet(validate,now);
        if(_closed)throw StateError('closed');
        return packet;
      }
      final result=await pending;
      if(_closed)throw StateError('closed');
      if(result.error!=null)Error.throwWithStackTrace(result.error!,result.stack!);
      final packet=result.packet!;
      // Re-check session capabilities at consumption, before applying or
      // acknowledging the packet. No decoder or cache runs in read-ahead.
      validate(packet.kind,packet.data.length);
      return packet;
    }finally{_ahead=null;_reading=false;}
  }
  Future<void> close()async{
    if(_closed)return;
    _closed=true;_ahead=null;
    try{await it.cancel();}catch(_){}
  }
}

// Keep one invisible character so Android backspace is observable on an empty field.
const _emptyInput=TextEditingValue(text:'\u200b',selection:TextSelection.collapsed(offset:1));
String? committedEdit(TextEditingValue v){
  if(v.composing.isValid&&!v.composing.isCollapsed)return null;
  if(v.text==_emptyInput.text)return null;
  return v.text.startsWith(_emptyInput.text)?v.text.substring(1):v.text;
}
// The painter reads the newest base and all dependent tiles at paint time.
// Limit texture residency and draw calls even if a sender never refreshes.
class DesktopLayers extends ChangeNotifier {
  // Pending bands are invisible to repaint, snapshots and atlas references.
  // Even an unrelated pointer repaint must see the last complete desktop.
  final _pending=<(ui.Image,Offset,bool)>[];
  void stageBand(ui.Image piece,int x,int y,{bool opaque=false}){
    _pending.add((piece,Offset(x.toDouble(),y.toDouble()),opaque));
  }
  void discardBands(){
    for(final piece in _pending){piece.$1.dispose();}
    _pending.clear();
  }
  int revision=0, paintedRevision=-1, paintCount=0;
  void _changed(){revision++;notifyListeners();}
  void markPainted(){paintedRevision=revision;paintCount++;}
  bool paintedAfter(int expected,int before)=>paintedRevision==expected&&paintCount>before;

  // A reused frame already has a complete desktop. Commit sparse changes
  // as one ordered overlay list, avoiding a second full-screen offscreen
  // render for every caret/typing refresh. Bounded residency: at most one
  // screen of overlays and eleven draw calls in addition to the base.
  // Only proven opaque pixels may replace covered layers; a PNG can have
  // alpha and must retain every underlying pixel until flattened.
  bool _commitOverlay(int w,int h){
    final next=List<(ui.Image,Offset)>.of(_tiles);
    final removed=<ui.Image>[];
    int area=_area;
    for(final (piece,at,opaque) in _pending){
      if(opaque){
        final right=at.dx+piece.width,bottom=at.dy+piece.height;
        next.removeWhere((p){
          if(p.$2.dx<at.dx||p.$2.dy<at.dy||p.$2.dx+p.$1.width>right||p.$2.dy+p.$1.height>bottom)return false;
          removed.add(p.$1);
          area-=p.$1.width*p.$1.height;
          return true;
        });
      }
      next.add((piece,at));area+=piece.width*piece.height;
    }
    if(next.length>=12||area>w*h)return false;
    _tiles..clear()..addAll(next);_area=area;
    _pending.clear(); // ownership now belongs to _tiles and removed
    for(final old in removed){old.dispose();}
    _changed();
    return true;
  }
  void commitBands(int w,int h,{required bool reuse,bool flatten=false}){
    if(_pending.isEmpty&&reuse)return;
    try{
      if(reuse&&(base?.width!=w||base?.height!=h))throw const FormatException('missing frame');
      for(final (piece,at,_) in _pending){
        if(at.dx<0||at.dy<0||at.dx+piece.width>w||at.dy+piece.height>h)throw const FormatException('band bounds');
      }
      if(reuse&&!flatten&&_commitOverlay(w,h))return;
      final rec=ui.PictureRecorder();
      final canvas=ui.Canvas(rec);
      if(reuse)draw(canvas,ui.Size(w.toDouble(),h.toDouble()),exact:true);
      final paint=ui.Paint()..isAntiAlias=false..filterQuality=ui.FilterQuality.none;
      for(final piece in _pending){canvas.drawImage(piece.$1,piece.$2,paint);}
      final pic=rec.endRecording();
      try{replace(pic.toImageSync(w,h));}finally{pic.dispose();}
    }finally{discardBands();}
  }
  ui.Image? base;
  final _tiles=<(ui.Image,Offset)>[];
  int _area=0;
  int get count=>_tiles.length;
  void replace(ui.Image? next){
    final old=base;
    base=next;
    for(final t in _tiles){t.$1.dispose();}
    _tiles.clear();_area=0;
    old?.dispose();
    _changed();
  }
  void append(ui.Image tile,int x,int y,{bool band=false,bool opaque=true}){
    final img=base;
    if(img==null||x<0||y<0||x+tile.width>img.width||y+tile.height>img.height){
      tile.dispose();throw const FormatException('tile');
    }
    final at=Offset(x.toDouble(),y.toDouble());
    final region=at & ui.Size(tile.width.toDouble(),tile.height.toDouble());
    if(opaque)_tiles.removeWhere((t){
      if(t.$2.dx<x||t.$2.dy<y||t.$2.dx+t.$1.width>region.right||t.$2.dy+t.$1.height>region.bottom)return false;
      _area-=t.$1.width*t.$1.height;t.$1.dispose();return true;
    });
    _tiles.add((tile,at));_area+=tile.width*tile.height;
    // Full-width strips replace the same coordinates on each refresh.
    // Keep one screen of them instead of flattening halfway through it.
    if(count>=12||(band?_area>img.width*img.height:_area*2>=img.width*img.height)){
      replace(snapshot());
    }else{_changed();}
  }
  void draw(ui.Canvas canvas,ui.Size size,{bool exact=false}){
    final img=base;
    if(img==null)return;
    canvas.save();
    canvas.scale(size.width/img.width,size.height/img.height);
    final paint=ui.Paint()..isAntiAlias=false..filterQuality=exact?ui.FilterQuality.none:ui.FilterQuality.low;
    canvas.drawImage(img,Offset.zero,paint);
    for(final t in _tiles){canvas.drawImage(t.$1,t.$2,paint);}
    canvas.restore();
  }
  void applyAtlas(ui.Image? atlas,List<int> ids,{int dy=0,List<(int,int)> runs=const []}){

    final img=base;
    if(img==null||ids.length>512||runs.length>512||
        (runs.isEmpty?dy!=0:dy==0||dy.abs()>512)||
        (atlas==null?ids.isNotEmpty||runs.isEmpty:
         ids.isEmpty||atlas.width!=min(16,ids.length)*32||atlas.height!=((ids.length+15)~/16)*32)){
      throw const FormatException('atlas shape');
    }
    final cols=(img.width+31)~/32;
    final total=cols*((img.height+31)~/32);
    int previous=-1;
    for(final id in ids){
      if(id<=previous||id>=total)throw const FormatException('tile index');
      previous=id;
    }
    int end=0;
    for(final (id,len) in runs){
      final y=id~/cols*32;
      if(id<end||len<1||id+len>total||id%cols+len>cols||
         y+dy<0||min(y+32,img.height)+dy>img.height){
        throw const FormatException('scroll bounds');
      }
      end=id+len;
    }
    final rec=ui.PictureRecorder();
    final canvas=ui.Canvas(rec);
    final source=runs.isEmpty?null:snapshot();
    if(source==null){
      draw(canvas,ui.Size(img.width.toDouble(),img.height.toDouble()),exact:true);
    }else{
      final copy=ui.Paint()..isAntiAlias=false..filterQuality=ui.FilterQuality.none;
      canvas.drawImage(source,Offset.zero,copy);
      for(final (id,len) in runs){
        final x=id%cols*32,y=id~/cols*32;
        final dst=ui.Rect.fromLTWH(x.toDouble(),y.toDouble(),
          min(len*32,img.width-x).toDouble(),min(32,img.height-y).toDouble());
        canvas.drawImageRect(source,dst.shift(Offset(0,dy.toDouble())),dst,copy);
      }
    }
    final paint=ui.Paint()..isAntiAlias=false..filterQuality=ui.FilterQuality.none;
    for(int i=0;i<ids.length;i++){
      final x=(ids[i]%cols)*32,y=(ids[i]~/cols)*32;
      final w=min(32,img.width-x).toDouble(),h=min(32,img.height-y).toDouble();
      canvas.drawImageRect(atlas!,ui.Rect.fromLTWH((i%16)*32.0,(i~/16)*32.0,w,h),
          ui.Rect.fromLTWH(x.toDouble(),y.toDouble(),w,h),paint);
    }
    final pic=rec.endRecording();
    try{replace(pic.toImageSync(img.width,img.height));}finally{pic.dispose();source?.dispose();}
  }
  ui.Image snapshot(){
    final img=base!;
    if(_tiles.isEmpty)return img.clone();
    final rec=ui.PictureRecorder();
    draw(ui.Canvas(rec),ui.Size(img.width.toDouble(),img.height.toDouble()),exact:true);
    final pic=rec.endRecording();
    try{return pic.toImageSync(img.width,img.height);}finally{pic.dispose();}
  }
  @override void dispose(){
    discardBands();base?.dispose();base=null;
    for(final t in _tiles){t.$1.dispose();}
    _tiles.clear();super.dispose();
  }
}
class _DesktopPainter extends CustomPainter {
  final DesktopLayers layers;
  _DesktopPainter(this.layers):super(repaint:layers);
  @override void paint(Canvas canvas,ui.Size size){
    layers.draw(canvas,size);
    layers.markPainted();
  }
  @override bool shouldRepaint(_DesktopPainter old)=>old.layers!=layers;
}
class SessionProbes {
  final _sent=<int,int>{};
  int _stamp=0;
  int start(int now){
    _stamp=_stamp%65535+1;
    if(_sent.length>=32)_sent.remove(_sent.keys.first);
    _sent[_stamp]=now;
    return _stamp;
  }
  int? finish(int stamp,int now){
    final start=_sent.remove(stamp);
    if(start==null||now<start||now-start>25000)return null;
    return now-start;
  }
}
class _ArrowPaint extends CustomPainter{
  const _ArrowPaint();
  @override void paint(Canvas canvas,ui.Size size){
    final path=ui.Path()..moveTo(1,1)..lineTo(1,17)..lineTo(5,13)
      ..lineTo(8,20)..lineTo(11,18.5)..lineTo(8,12)..lineTo(14,12)..close();
    canvas.drawPath(path,ui.Paint()..color=Colors.black..style=ui.PaintingStyle.stroke..strokeWidth=2);
    canvas.drawPath(path,ui.Paint()..color=Colors.white);
  }
  @override bool shouldRepaint(_ArrowPaint old)=>false;
}
class _Remote extends StatefulWidget {
  final String local,password,name,ticket;
  const _Remote(this.local,this.password,this.name,this.ticket);
  @override State<_Remote> createState()=>_RemoteState();
}
class _RemoteState extends State<_Remote> with WidgetsBindingObserver{
  bool get mobileIme=>Platform.isAndroid;
  bool get desktopIme=>Platform.isWindows;
  final keys=FocusNode();
  void focusRemote(){
    if(desktopIme&&modeIndex!=3&&!zoom){
      if(!imeFocus.hasFocus){ime.value=_emptyInput;imeFocus.requestFocus();}
    }else{keys.requestFocus();}
  }
  final pointerPreview=ValueNotifier<Offset?>(null);
  Timer? clearPreview;
  void preview(Offset pos){
    if(!mobileIme||modeIndex==3||zoom)return;
    pointerPreview.value=pos;
    clearPreview?.cancel();
    clearPreview=Timer(const Duration(milliseconds:340),(){pointerPreview.value=null;});
  }
  final imeFocus=FocusNode();
  final ime=TextEditingController.fromValue(_emptyInput);
  void commitInput(String text)=>batchOps((){
    for(final u in text.replaceAll('\r\n','\n').codeUnits){
      if(u==10||u==13){send(7,13);}else if(u==9){send(7,9);}else if(u>=32){send(6,u);}
    }
  });
  void imeEdit(){
    if(!imeFocus.hasFocus||!mounted||!ready||typing||modeIndex==3||zoom||ModalRoute.of(context)?.isCurrent!=true)return;
    final result=committedEdit(ime.value);
    if(result==null)return;
    ime.value=_emptyInput;
    if(result.isEmpty){send(7,8);}else{commitInput(result);}
  }
  Widget inputSurface()=>Positioned(left:0,bottom:0,width:1,height:1,child:IgnorePointer(child:ExcludeSemantics(
    child:Opacity(opacity:0,child:TextField(autofocus:desktopIme,controller:ime,focusNode:imeFocus,onTapOutside:(_){},
      decoration:null,showCursor:false,enableInteractiveSelection:false,enableSuggestions:false,
      autocorrect:false,enableIMEPersonalizedLearning:false,keyboardType:TextInputType.multiline,
      textInputAction:TextInputAction.newline,maxLines:null,style:const TextStyle(fontSize:1),
      onEditingComplete:(){},onSubmitted:(_)=>send(7,13))))));
  Widget sessionBar(){
    Widget tool(IconData icon,String tip,VoidCallback action,{Color color=Colors.white})=>IconButton(
      tooltip:tip,icon:Icon(icon,size:18,color:color),padding:EdgeInsets.zero,
      constraints:const BoxConstraints.tightFor(width:36,height:30),onPressed:action);
    return Positioned(top:0,left:0,right:0,child:Align(alignment:Alignment.topCenter,child:Material(
      color:const Color(0xec161a22),elevation:4,borderRadius:const BorderRadius.vertical(bottom:Radius.circular(9)),
      child:Row(mainAxisSize:MainAxisSize.min,children:[
        tool(Icons.settings_outlined,Msg.sessionSettings.text,options),
        tool(full?Icons.fullscreen_exit:Icons.fullscreen,full?Msg.exitFull.text:Msg.immersive.text,()=>setState(()=>fullscreen(!full))),
        tool(Icons.cancel_outlined,Msg.disconnect.text,(){cancelGesture();Navigator.pop(context);},color:const Color(0xffff908b)),
      ]))));
  }
  KeyEventResult onKey(FocusNode node,KeyEvent e){
    if(e is KeyUpEvent||typing||ModalRoute.of(context)?.isCurrent!=true)return KeyEventResult.ignored;
    final editing=imeFocus.hasFocus;
    if(editing&&!desktopIme)return KeyEventResult.ignored;
    final composing=ime.value.composing;
    if(editing&&composing.isValid&&!composing.isCollapsed)return KeyEventResult.skipRemainingHandlers;
    if(Platform.isWindows&&e.logicalKey==LogicalKeyboardKey.f11&&HardwareKeyboard.instance.isControlPressed){
      setState(()=>fullscreen(!full));return KeyEventResult.handled;
    }
    if(full&&e.logicalKey==LogicalKeyboardKey.escape){setState(()=>fullscreen(false));return KeyEventResult.handled;}
    if(!ready || modeIndex==3 || zoom)return KeyEventResult.handled;
    final fn=RegExp(r'^F([1-9]|1[0-2])$').firstMatch(e.logicalKey.keyLabel);
    if(fn!=null){send(7,111+int.parse(fn[1]!));return KeyEventResult.handled;}
    if(e.logicalKey==LogicalKeyboardKey.tab&&HardwareKeyboard.instance.isAltPressed){send(13,9);return KeyEventResult.handled;}
    final action={LogicalKeyboardKey.pageUp:33,LogicalKeyboardKey.pageDown:34,LogicalKeyboardKey.end:35,LogicalKeyboardKey.home:36,LogicalKeyboardKey.numpadEnter:13,LogicalKeyboardKey.enter:13,LogicalKeyboardKey.tab:9,
      LogicalKeyboardKey.escape:27,LogicalKeyboardKey.backspace:8,
      LogicalKeyboardKey.delete:46,LogicalKeyboardKey.arrowLeft:37,
      LogicalKeyboardKey.arrowRight:39,LogicalKeyboardKey.arrowUp:38,
      LogicalKeyboardKey.arrowDown:40}[e.logicalKey];
    if(action!=null){send(7,action);return KeyEventResult.handled;}
    if(HardwareKeyboard.instance.isControlPressed){
      final key=e.logicalKey.keyLabel.toUpperCase();
      if(key.length==1 && 'ACVXZYS'.contains(key))send(13,key.codeUnitAt(0));
      return KeyEventResult.handled;
    }
    if(HardwareKeyboard.instance.isAltPressed)return KeyEventResult.handled;
    // Let Windows commit printable text through TextInput, once per edit.
    if(editing)return KeyEventResult.skipRemainingHandlers;
    for(final unit in e.character?.codeUnits??const <int>[]){if(unit>=32)send(6,unit);}
    return KeyEventResult.ignored;
  }
  Socket? socket;
  final layers=DesktopLayers();
  ui.Image? get picture=>layers.base;
  set picture(ui.Image? next)=>layers.replace(next);
  bool layoutChanged=false;
  String status=Msg.verifying.text;
  bool ready=false;
  int modeIndex=0,quality=1,soundStatus=0;
  bool software=false,listen=false,monitor=false,zoom=false,enhanced=false,rightNext=false;
  final config=_SessionConfig();
  final hw=_Accelerator();
  SoftwareFrameDecoder softwareDecoder=SoftwareFrameDecoder();
  final messages=<Map<String,dynamic>>[];
  _Clip? clip;
  Uint8List? lastJpeg;
  Future<void> snapshot()async{
    final current=picture;
    if(current==null)return;
    final jpg=lastJpeg;
    final name='PigDesk-'+DateTime.now().millisecondsSinceEpoch.toString();
    if(jpg!=null){_saveAs(context,name+'.jpg',jpg);return;}
    final copy=layers.snapshot();
    try{
      final bytes=await copy.toByteData(format:ui.ImageByteFormat.png);
      if(mounted&&bytes!=null)_saveAs(context,name+'.png',Uint8List.sublistView(bytes));
    }finally{copy.dispose();}
  }
  Future<void> mergePatch(Uint8List data)async{
    final base=picture;
    if(base==null||base.width!=config.width||base.height!=config.height)throw const FormatException('base');
    final header=ByteData.sublistView(data);
    final x=header.getUint16(0),y=header.getUint16(2);
    final payload=Uint8List.sublistView(data,4);
    final tile=await decodeFrame(payload);
    if(!mounted||base!=picture){tile.dispose();return;}
    layers.append(tile,x,y,opaque:payload.length>1&&payload[0]==255&&payload[1]==216);
  }
  Future<void> mergeAtlas(Uint8List data,{bool scroll=false})async{
    final img=picture;
    if(img==null||img.width!=config.width||img.height!=config.height)throw const FormatException('atlas base');
    int dy=0;
    final runs=<(int,int)>[];
    if(scroll){
      final header=ByteData.sublistView(data);
      dy=header.getInt16(0);
      final count=header.getUint16(2);
      if(!scrollSupported||count<1||count>512||data.length<4+4*count){
        throw const FormatException('scroll header');
      }
      for(int i=0;i<count;i++){runs.add((header.getUint16(4+4*i),header.getUint16(6+4*i)));}
      data=Uint8List.sublistView(data,4+4*count);
      if(data.isEmpty){layers.applyAtlas(null,[],dy:dy,runs:runs);return;}
      if(data.length<2)throw const FormatException('scroll tail');
    }
    final b=ByteData.sublistView(data);
    final n=b.getUint16(0);
    if(n<1||n>512||data.length<2*n+6)throw const FormatException('atlas length');
    final ids=List<int>.generate(n,(i)=>b.getUint16(2+2*i));
    final payload=Uint8List.sublistView(data,2+n*2);
    final rgb=payload[0]==0&&payload[1]==0;
    final tile=rgb?await decodeInk(payload,min(16,n)*32,((n+15)~/16)*32,atlas:true):await decodeFrame(payload);
    try{
      if(mounted&&img==picture)layers.applyAtlas(tile,ids,dy:dy,runs:runs);
    }finally{tile.dispose();}
  }
  void present(Stopwatch watch,{required int priorRevision,bool rebuild=false,bool credited=false,RelayPacket? packet}){
    final sampled=meter.elapsed.elapsedMilliseconds>=1000;
    // A complete patch, atlas, scroll or JPEG can identify slow tagged
    // input. It never supplies a full-frame trial result or timing series.
    frameSubmitted(priorRevision:priorRevision,singlePacket:true,
      firstMs:packet==null?null:packet.headerUs~/1000,
      receivedMs:packet==null?null:packet.receivedUs~/1000);
    meter.frame(watch.elapsedMicroseconds/1000);
    if(!credited)send(0);
    if(rebuild||layoutChanged||unread!=shownUnread||sampled&&(monitor||clip!=null)){
      setState((){shownUnread=unread;layoutChanged=false;});
    }
  }
  void saveClip(){
    final c=clip;
    if(c==null)return;
    setState(()=>clip=null);if(ready)syncOptions();
    if(c.frames.isNotEmpty){
      final data=makeClip(c.frames,c.w,c.h,c.watch.elapsedMilliseconds);
      _saveAs(context,'PigDesk-${DateTime.now().millisecondsSinceEpoch}.avi',data);
    }
  }
  bool adaptive=_prefs['adaptive']==1;
  bool textureShown=false;
  int shownUnread=0;
  bool channel=false;
  int unread=0;
  bool full=false,follow=true;
  void fullscreen(bool next,{bool landscape=false}){
    cancelGesture();
    full=next;
    if(Platform.isWindows){
      DynamicLibrary.executable().lookupFunction<Void Function(Int32),void Function(int)>('PigFullscreen')(next?1:0);
    }else if(Platform.isAndroid){
      SystemChrome.setPreferredOrientations(next&&landscape?
        [DeviceOrientation.landscapeLeft,DeviceOrientation.landscapeRight]:[]);
      SystemChrome.setEnabledSystemUIMode(next?SystemUiMode.immersiveSticky:SystemUiMode.edgeToEdge);
    }
  }
  void setScale(double target){
    final box=viewport.currentContext?.findRenderObject() as RenderBox?;
    if(box==null)return;
    final scale=target.clamp(1.0,5.0).toDouble();
    final pos=box.size.center(Offset.zero)*(1-scale);
    transform.value=Matrix4.identity()..translate(pos.dx,pos.dy)..scale(scale);
  }
  void panEdge(Offset at){
    final scale=transform.value.getMaxScaleOnAxis();
    if(!follow||scale<=1)return;
    final box=viewport.currentContext?.findRenderObject() as RenderBox?;
    if(box==null)return;
    final pos=box.globalToLocal(at);
    final old=transform.value.getTranslation();
    double adjust(double now,double v,double size)=>(now+(v<28?12:v>size-28?-12:0)).clamp(size*(1-scale),0).toDouble();
    transform.value=Matrix4.identity()..translate(adjust(old.x,pos.dx,box.size.width),adjust(old.y,pos.dy,box.size.height))..scale(scale);
  }
  int jpegWait=0;
  void fallback(){
    hw.close();config.hardware=false;jpegWait=0;
    if(!mounted)return;
    syncOptions();
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content:Text(Msg.noHardware.text)));
  }
  final transform=TransformationController();
  final meter=_Meter();
  final clock=Stopwatch()..start();
  final panelStyle=Map.of(_prefs);
  Timer? ping;
  final probes=SessionProbes();
  final arrow=ValueNotifier<Offset?>(null);
  bool arrowSupported=false,scrollSupported=false,bandsSupported=false,pngSupported=false;
  bool reuseSupported=false,hasBandReference=false;
  bool usesPrior=false;
  int bandRow=0,bandCost=0;
  int bandHeaderUs=0,bandBytes=0,bandReported=0,bandBaseRevision=0;
  String lastFullFrame='';
  int firstPieceMs=0;
  final fullTimings=<(int,int,int)>[];
  String timingKey='';
  String fullTimingsLabel(){
    final n=fullTimings.length;
    if(n==0)return '';
    String stats(List<int> values){
      values.sort();
      final median=((values[(n-1)~/2]+values[n~/2])/2).round();
      return '$median / ${values[(n*95+99)~/100-1]}';
    }
    return '$timingKey · n=$n · P50 / P95 (ms)\n${Msg.inputStages.text}\n'
      '${stats([for(final v in fullTimings)v.$1])} · ${stats([for(final v in fullTimings)v.$2])} · ${stats([for(final v in fullTimings)v.$3])}';
  }
  String fullResult='',probeRoute='',probePath='';
  int probeId=0,probeStart=-1,probeFirst=0,probeNext=0,probeEpoch=0;
  bool measuring=false,quickTrial=false,probeReceived=false;
  int wireReadStart=-1,probeWireWait=0;
  Timer? probeTimeout;
  int lineTicket=0,lineQuality=0,lineScreen=0,lineWidth=0,lineHeight=0,slowFrames=0,slowReplies=0;
  bool get frameCapable=>ready&&reuseSupported&&adaptive&&!config.hardware&&clip==null;
  int pendingRouteUntil=0,lateFirst=0,retryRouteAt=0;
  void scheduleRouteCheck(){
    pendingRouteUntil=clock.elapsedMilliseconds+30000;
  }
  int lastPair=0,lastPairAt=-4000,lastSurvey=0;
  Timer? trialPoll;
  Map<String,dynamic>? routeSnapshot()=>_bridge?.read();
  void pollRoute(){
    final status=routeSnapshot();
    if(status==null){setTrialPolling(false);return;}
    lineTick(status);
  }
  void setTrialPolling(bool active){
    if(active){
      trialPoll??=Timer.periodic(const Duration(milliseconds:100),(_)=>pollRoute());
    }else{
      trialPoll?.cancel();
      trialPoll=null;
    }
  }
  void lineTick(Map<String,dynamic> s){
    final now=clock.elapsedMilliseconds;
    final peerRelay=s['PeerRelayed']==true;
    final int pair=s['Route']=='Relay'&&!peerRelay?(s['PairRegion']??0):0;
    if(ready&&reuseSupported&&pair>=0&&pair<=999&&(pair!=lastPair||pair!=0&&now-lastPairAt>=3000)){
      writeOp(12,0xfb00|(pair>>8),((pair&255)<<8)|25);
      lastPair=pair;lastPairAt=now;
    }
    if(s['Route']=='Direct'||peerRelay||s['Comparing']==true||(s['ManualLine']??0)!=0)pendingRouteUntil=0;
    final foreground=WidgetsBinding.instance.lifecycleState==AppLifecycleState.resumed;
    var launched=false;
    if(foreground&&now>=retryRouteAt&&now<pendingRouteUntil&&now-lastLineInput>=3250&&s['Route']=='Relay'&&!peerRelay&&s['LineBusy']!=true&&frameCapable&&probeStart<0){
      if(_bridge?.line(-3)==1){pendingRouteUntil=0;launched=true;}else{retryRouteAt=now+3000;}
    }
    // Only request timing hints on an active automatic survey. Hosts
    // without this extension ignore the reserved display operation.
    final int survey=s['RouteSurvey']??0;
    final automatic=(s['ManualLine']??0)==0;
    final activeRelay=foreground&&frameCapable&&s['Route']=='Relay'&&!peerRelay;
    // A newly accepted scan has no survey ID in this snapshot. Look
    // for it on the fast tick while the local probes are still running.
    final scanning=automatic&&(launched||s['LineBusy']==true&&(s['LineNotice']=='scan'||survey>0));
    setTrialPolling(activeRelay&&(scanning||s['Comparing']==true));
    if(survey>0&&survey<=65535&&survey!=lastSurvey&&activeRelay&&automatic){
      lastSurvey=survey;
      writeOp(12,0xfa00|(survey>>8),((survey&255)<<8)|25);
    }
    final int ticket=s['FrameTicket']??0;
    if(lineTicket!=0&&lineTicket!=ticket)endProbe(Msg.probeFail.text);
    if(ticket==0||probeStart>=0)return;
    if(!foreground||!frameCapable||s['Route']!='Relay'||peerRelay){
      _bridge?.frame(ticket,0,0,0,0,0,0);
      return;
    }
    if(clock.elapsedMilliseconds<probeNext)return;
    lineTicket=ticket;lineQuality=quality;lineScreen=config.screen;
    lineWidth=config.width;lineHeight=config.height;
    beginFull();
  }
  void noteTransfer(int ms){
    if(!frameCapable||lineTicket!=0||ms<280){slowFrames=0;return;}
    if(++slowFrames>=2){
      slowFrames=0;
      scheduleRouteCheck();
    }
  }
  bool get canMeasure=>frameCapable&&monitor&&probeStart<0&&clock.elapsedMilliseconds>=probeNext;
  void requestFull(){
    if(canMeasure)beginFull();
  }
  // Deliver the negotiated options and the associated frame ticket in
  // one synchronous socket write. Preserve legacy command order.
  void beginFull()=>batchOps((){
    syncOptions();
    probeId=probeId%255+1;
    probeRoute=route;
    probePath=samplePath;probeEpoch=routeEpoch;
    if(lineTicket==0)fullResult=Msg.probeWait.text;
    quickTrial=false;probeFirst=0;probeStart=clock.elapsedMicroseconds;
    probeWireWait=0;probeReceived=false;
    probeNext=clock.elapsedMilliseconds+4000;
    writeOp(12,0xff00|probeId,25);
    // A route ticket may spend up to 4.5s waiting for the next probe
    // slot. Return a distinct, actual client timeout before its 24s
    // native deadline. A manual full-refresh diagnostic stays at 20s.
    probeTimeout=Timer(Duration(seconds:lineTicket==0?20:18),()=>endProbe(Msg.probeFail.text,timedOut:true));
  });
  void endProbe(String result,{int ms=0,int bytes=0,bool timedOut=false}){
    probeTimeout?.cancel();
    final started=probeStart>=0;
    final waitingUs=probeWireWait+(started&&wireReadStart>=0?max(0,clock.elapsedMicroseconds-max(wireReadStart,probeStart)):0);
    final receiveStall=timedOut&&started&&relayReceiveStall(complete:probeReceived,waiting:wireReadStart>=0,
        wireWaitUs:waitingUs.toInt(),foreground:WidgetsBinding.instance.lifecycleState==AppLifecycleState.resumed);
    if(quickTrial&&lineTicket!=0&&started&&ms>0){
      probeNext=clock.elapsedMilliseconds+relayTrialPause(ms,bytes,first:probeFirst);
    }
    probeStart=-1;measuring=false;
    if(lineTicket!=0){
      final valid=started&&frameCapable&&lineQuality==quality&&lineScreen==config.screen&&
          lineWidth==config.width&&lineHeight==config.height&&validSize(lineWidth,lineHeight)&&
          probeEpoch==routeEpoch&&probePath==samplePath;
      // Only an actual timer on an unchanged, still active two-end relay
      // path receives -1. Invalid packets, cancelled tickets, layout
      // changes, missing support and superseded paints remain 0.
      final status=receiveStall&&valid?_bridge?.read():null;
      final stalled=receiveStall&&valid&&status?['FrameTicket']==lineTicket&&
          status?['Route']=='Relay'&&status?['PeerRelayed']!=true&&
          (status?['PeerHomeDERP']??'')!=''&&pathKey(status)==probePath;
      _bridge?.frame(lineTicket,stalled?-1:valid?ms:0,stalled?0:bytes,config.width,config.height,lineQuality,valid&&ms>0?probeFirst:0);
      lineTicket=0;
    }else{
      fullResult=result;
    }
  }
  Offset cursor=const Offset(.5,.5),origin=Offset.zero;
  final touches=<int>{};
  final viewport=GlobalKey();
  final fingers=<int,Offset>{};
  double separation=0,startZoom=1;
  int intent=0,focusId=0;
  bool pan=false,typing=false;
  double remainder=0;
  Offset startPoint=Offset.zero,lastCenter=Offset.zero,initialA=Offset.zero,initialB=Offset.zero;
  int askedAt=-10000;
  void invalidateFocus(){focusId=focusId%65535+1;askedAt=-10000;}
  void place(double scale,Offset offset,ui.Size size){
    final box=viewport.currentContext?.findRenderObject() as RenderBox?;
    if(box==null)return;
    double bound(double delta,double screen,double image){
      final margin=(screen-image)*scale/2;
      if(image*scale<=screen)return screen*(1-scale)/2;
      return delta.clamp(screen*(1-scale)+margin,-margin).toDouble();
    }
    transform.value=Matrix4.identity()..translate(bound(offset.dx,box.size.width,size.width),
      bound(offset.dy,box.size.height,size.height))..scale(scale);
  }
  void shift(Offset delta,ui.Size size){
    final old=transform.value.getTranslation();
    place(transform.value.getMaxScaleOnAxis(),Offset(old.x,old.y)+delta,size);
  }
  void twoMove(ui.Size size){
    if(fingers.length!=2||intent==3)return;
    final a=fingers.values.first,b=fingers.values.last;
    final center=(a+b)/2,gap=(a-b).distance;
    final travel=center-pivot;
    final spread=(gap-separation).abs();
    final da=(a-initialA).distance,db=(b-initialB).distance;
    if(max(da,db)>6)moved=true;
    if(intent==0){
      if(min(da,db)<2&&max(da,db)<32)return;
      final parallel=(a.dy-initialA.dy)*(b.dy-initialB.dy)>0&&travel.dy.abs()>6;
      if(_prefs['pinch']==1&&separation>10&&!parallel&&spread>max(11,separation*.04)&&spread>travel.distance*1.3){
        intent=2;
      }else if((_prefs['pairPan']==1?travel.distance:travel.dy.abs())>=8){
        intent=1;
      }else{return;}
      moved=true;
    }
    if(intent==2){
      final scale=(startZoom*gap/separation).clamp(1.0,5.0).toDouble();
      final box=viewport.currentContext?.findRenderObject() as RenderBox?;
      if(box!=null){
        final anchor=transform.toScene(box.globalToLocal(lastCenter));
        place(scale,box.globalToLocal(center)-anchor*scale,size);
      }
    }else if(_prefs['pairPan']==1){
      shift(center-lastCenter,size);
    }else{
      remainder+=(center.dy-lastCenter.dy)*6*(_prefs['wheel']!/10)*(_prefs['reverse']==1?-1:1);
      final amount=remainder.round();
      remainder-=amount;
      if(amount!=0)send(5,amount.clamp(-600,600).toInt());
    }
    lastCenter=center;
  }
  Offset pivot=Offset.zero;
  DateTime? lastTap;
  Offset lastPos=Offset.zero;
  bool moved=false,dragging=false,multi=false;
  DateTime pressed=DateTime.now();
  int? capturePeak,gatePeak;
  String route='';
  bool inputTags=false;
  int nextTag=0,frameTag=0,routeEpoch=0;
  String samplePath='';
  String pathKey(Map<String,dynamic>? s){
    final path=s?['Route']??'Unknown';
    return path=='Relay'?(s?['PeerRelayed']==true?'Relay UDP peer':'Relay ${s?['HomeDERP']??''} / ${s?['PeerHomeDERP']??''}'.trim()):path.toString();
  }
  final inputTimes=<int,int>{};
  final feedbackMs=<int>[];
  final targetWatch=RelayTargetWatch();
  int missedPaints=0;
  String feedbackLabel(){
    final sorted=feedbackMs.toList()..sort();
    final n=sorted.length;
    final mid=(sorted[(n-1)~/2]+sorted[n~/2])/2;
    return '${Msg.inputFrame.text} P50 ${mid.round()} / P95 ${sorted[(n*95+99)~/100-1]} ms (n=$n)';
  }
  void noteArrival(int start,int? firstMs,int receivedMs){
    lateFirst=firstMs!=null&&firstMs-start>=120&&firstMs<=receivedMs?lateFirst+1:0;
    if(receivedMs-start>=500||lateFirst>=3||lateFirst>=2&&firstMs!=null&&firstMs-start>=300){lateFirst=0;scheduleRouteCheck();}
  }
  void frameSubmitted({required int priorRevision,int? firstMs,int? receivedMs,String? series,bool manual=false,bool singlePacket=false}){
    // The host can coalesce several inputs into one image. An earlier
    // skipped tag cannot become a new sample after a later one is used.
    if(frameTag!=0&&inputTimes.containsKey(frameTag)){
      while(inputTimes.keys.first!=frameTag){inputTimes.remove(inputTimes.keys.first);}
    }
    final start=inputTimes.remove(frameTag);
    frameTag=0;
    if(start==null)return;
    // Include the pre-header wait, which transfer-only statistics omit.
    if(!manual&&!singlePacket&&receivedMs!=null&&frameCapable&&samplePath.startsWith('Relay')){
      noteArrival(start,firstMs,receivedMs);
    }
    if(singlePacket&&(probeStart>=0||lineTicket!=0||WidgetsBinding.instance.lifecycleState!=AppLifecycleState.resumed))return;
    final targetSample=!manual&&frameCapable&&samplePath.startsWith('Relay ')&&samplePath!='Relay UDP peer'&&
        firstMs!=null&&receivedMs!=null&&firstMs>=start&&receivedMs>=firstMs;
    if(manual||!monitor&&!targetSample)return;
    final epoch=routeEpoch,revision=layers.revision,before=layers.paintCount;
    WidgetsBinding.instance.addPostFrameCallback((_){
      if(!mounted||epoch!=routeEpoch||!ready||WidgetsBinding.instance.lifecycleState!=AppLifecycleState.resumed)return;
      // A post-frame callback alone may correspond to the cursor/toolbar
      // or a newer frame. Require this particular committed desktop to
      // have been painted. It measures Flutter command submission, not
      // GPU completion or the physical panel's scan-out.
      if(revision==priorRevision||!layers.paintedAfter(revision,before)||pathKey(routeSnapshot())!=samplePath){
        if(targetSample)targetWatch.reset();
        if(monitor){missedPaints++;if(missedPaints==1)setState((){});}
        return;
      }
      final elapsed=clock.elapsedMilliseconds-start;
      if(targetSample&&frameCapable&&elapsed>=receivedMs-start){
        if(singlePacket)noteArrival(start,firstMs,receivedMs);
        if(targetWatch.note(clock.elapsedMilliseconds,firstMs-start,receivedMs-start,elapsed))scheduleRouteCheck();
      }
      if(!monitor)return;
      if(!singlePacket&&series!=null&&firstMs!=null&&receivedMs!=null&&firstMs>=start&&receivedMs>=firstMs&&elapsed>=receivedMs-start){
        if(timingKey!=series){fullTimings.clear();timingKey=series;}
        if(fullTimings.length==64)fullTimings.removeAt(0);
        fullTimings.add((firstMs-start,receivedMs-start,elapsed));
      }
      // Refresh with the regular monitor sample instead of rebuilding
      // the remote screen on every key stroke.
      if(feedbackMs.length==64)feedbackMs.removeAt(0);
      feedbackMs.add(elapsed);
      if(feedbackMs.length==1)setState((){});
    });
    WidgetsBinding.instance.ensureVisualUpdate();
  }
  void syncOptions({List<int>? proof})=>batchOps((){
    // Only the proof and display settings may be sent before acceptance.
    // Keep ready false until the host has verified the proof.
    if(proof==null&&!ready)return;
    if(proof!=null)burst!.add(proof);
    final status=_bridge?.read();
    final path=status?['Route'];
    final key=pathKey(status);
    if(key!=samplePath){
      if(probeStart>=0)endProbe(Msg.probeFail.text);
      routeEpoch++;lateFirst=0;targetWatch.reset();samplePath=key;lastFullFrame='';
      inputTimes.clear();feedbackMs.clear();fullTimings.clear();missedPaints=0;
    }
    if(monitor){
      route=path=='Direct'?Msg.direct.text:path=='Relay'?Msg.relay.text:Msg.pending.text;
      if(path=='Relay'&&status?['PeerRelayed']==true)route+=' · UDP';
      final ms=status?['PathMS'];
      if(ms is int&&ms>0){
        final region=status?['ProbeRegion'];
        final label=path=='Relay'&&status?['PeerRelayed']!=true&&region is String&&region.isNotEmpty?' DERP $region':'';
        route+=' · ${Msg.pathProbe.text}$label $ms ms';
      }
    }
    final stamp=probes.start(clock.elapsedMilliseconds);
    writeOp(11,config.w,config.h);
    final screen=config.screen<<8|(config.custom?config.fps:0);
    final flags=(config.hardware?256:0)|(config.hide?512:0)|1024|
        (clip==null&&!config.hardware?34816:0)|(adaptive?4096:0)|
        ((monitor||lineTicket!=0)?8192:0)|(path=='Relay'?16384:0);
    writeOp(12,screen,flags|(reuseSupported?63:pngSupported?31:bandsSupported?15:scrollSupported?7:arrowSupported?3:1));
    if(reuseSupported){writeOp(12,0xfe01,25);writeOp(12,0xfe02,25);writeOp(12,0xfe03,25);writeOp(12,0xfe04,25);writeOp(12,0xfe05,25);writeOp(12,0xfe06,25);writeOp(12,0xfe07,25);writeOp(12,0xfe08,25);writeOp(12,0xfe09,25);writeOp(12,0xfe0a,25);}
    if(proof!=null){
      if(path!='Direct')writeOp(12,screen,flags|25);
      writeOp(12,screen,flags|9);
    }
    writeOp(10,(quality<<8)|(listen?1:0),stamp);
  });
  void updateOptions(VoidCallback fn){
    cancelGesture();
    setState(fn);
  }
  void cancelGesture(){
    moveTimer?.cancel();moveTimer=null;queuedMove=null;
    clearPreview?.cancel();pointerPreview.value=null;
    if(imeFocus.hasFocus)imeFocus.unfocus();
    if(dragging)send(9);
    dragging=false;pointer=null;multi=false;touches.clear();fingers.clear();intent=0;invalidateFocus();lastTap=null;rightNext=false;
  }
  void options()async{
    cancelGesture();
    await showModalBottomSheet<void>(context:context,isScrollControlled:true,useSafeArea:true,
      builder:(_)=>_SessionMenu(this));
    if(mounted)focusRemote();
  }
  Future<ui.Image> decodeInk(Uint8List data,int width,int height,{bool atlas=false})async{
    if(data.length<11||data.length>2097152)throw const FormatException('RGB length');
    final meta=ByteData.sublistView(data);
    final w=meta.getUint16(2),h=meta.getUint16(4);
    if(!validSize(w,h)||w*h>1500000)throw const FormatException('RGB dimensions');
    if(atlas){
      if(!reuseSupported||meta.getUint16(0)!=0||width!=w||height!=h)throw const FormatException('RGB atlas');
    }else{
      nextBandRow(bandRow,meta.getUint16(0),width,height,w,h);
    }
    final size=4*w*h;
    final dst=malloc<Uint8>(size);
    try{
      decodeInkInto(data,dst,size);
      final done=Completer<ui.Image>();
      ui.decodeImageFromPixels(dst.asTypedList(size),w,h,ui.PixelFormat.rgba8888,done.complete);
      return await done.future;
    }finally{malloc.free(dst);}
  }
  void decodeInkInto(Uint8List data,Pointer<Uint8> dst,int size){
    final src=malloc<Uint8>(data.length);
    try{
      src.asTypedList(data.length).setAll(0,data);
      if(_bridge?.ink(src,data.length,dst,size)!=1)throw const FormatException('RGB stream');
    }finally{malloc.free(src);}
  }
  Future<ui.Image> decodeFrame(Uint8List data)async{
    final descriptor=await ui.ImmutableBuffer.fromUint8List(data);
    try{
      final meta=await ui.ImageDescriptor.encoded(descriptor);
      try{
        if(!validSize(meta.width,meta.height))throw StateError('dimensions');
        if(software){
          try{return await _pixels(meta,data,softwareDecoder);}catch(_){
            softwareDecoder.close();
            if(!mounted)rethrow;
            softwareDecoder=SoftwareFrameDecoder();
            software=false;
            if(mounted)ScaffoldMessenger.of(context).showSnackBar(SnackBar(content:Text(Msg.fallbackDecoder.text)));
          }
        }
        final codec=await meta.instantiateCodec();
        try{return (await codec.getNextFrame()).image;}finally{codec.dispose();}
      }finally{meta.dispose();}
    }finally{descriptor.dispose();}
  }
  int? pointer;
  @override void didChangeAppLifecycleState(AppLifecycleState state){
    if(state==AppLifecycleState.resumed)return;
    setTrialPolling(false);
    inputTimes.clear();lateFirst=0;targetWatch.reset();
    if(lineTicket!=0&&probeStart>=0)endProbe(Msg.probeFail.text);
  }
  @override void initState(){super.initState();WidgetsBinding.instance.addObserver(this);run();
    hw.onVisible=(){
      if(mounted&&config.hardware)setState(()=>textureShown=true);
    };
    ime.addListener(imeEdit);
    modeIndex=_prefs['mode']!;quality=_prefs['quality']!;
    monitor=_prefs['monitor']==1;listen=_prefs['listen']==1;
    software=_prefs['decode']==1;config.hardware=_prefs['decode']==2;
    if(software)unawaited(softwareDecoder.warm());
    config.speed=_prefs['speed']!/10;
    if(_prefs['fps']!=0){
      config.custom=true;config.w=_prefs['width']!;config.h=_prefs['height']!;config.fps=_prefs['fps']!;
    }
  }
  @override void dispose(){WidgetsBinding.instance.removeObserver(this);probeTimeout?.cancel();if(full)fullscreen(false);moveTimer?.cancel();clearPreview?.cancel();pointerPreview.dispose();arrow.dispose();hw.close();softwareDecoder.close();ping?.cancel();trialPoll?.cancel();transform.dispose();_play(null);ime.removeListener(imeEdit);ime.dispose();imeFocus.dispose();keys.dispose();socket?.destroy();layers.dispose();super.dispose();}
  Future<void> run()async{
    final strips=RelayStrips();
    RelayRgbaFrame? fused;
    RelayPacketReader? packets;
    try{
      final port=int.parse(widget.local.split(':').last);
      final s=await Socket.connect(InternetAddress.loopbackIPv4,port,timeout:const Duration(seconds:6));
      if(!mounted){s.destroy();return;}
      socket=s;s.setOption(SocketOption.tcpNoDelay,true);
      s.add(base64Decode(widget.ticket));
      final reader=packets=RelayPacketReader(s.timeout(const Duration(seconds:25)));
      final mode=(await reader.take(1))[0];
      final challenge=await reader.take(48);
      if(!mounted)return;
      if(mode==0 && widget.password.isEmpty){
        syncOptions(proof:challenge.sublist(16));
      }else if(mode==1 && widget.password.isNotEmpty){
        final key=_derive(widget.password,challenge.sublist(0,16));
        syncOptions(proof:Hmac(sha256,key).convert(challenge).bytes);
      }else{throw StateError('access mode changed');}
      if((await reader.take(1))[0]!=1){status=Msg.refused.text;return;}
      if(!mounted)return;
      ready=true;
      ping=Timer.periodic(const Duration(milliseconds:500),(t){
        if(trialPoll==null)pollRoute();
        if(t.tick%4==0)syncOptions();
      });
      void validatePacket(int kind,int length){
        if(kind>22||kind==22&&(length<6||length>34||length%4!=2)||kind==21&&(!reuseSupported||length>131074)||kind==20&&(!reuseSupported||length<11||length>2097152)||kind==19&&(!reuseSupported||length!=1)||kind==18&&(!reuseSupported||length<10||length>2097152)||kind==17&&(!reuseSupported||length<12||length>8192)||kind==16&&length!=1&&length!=2||kind==15&&(!reuseSupported||length!=4)||kind==14&&(!inputTags||length!=2)||(kind==12||kind==13)&&(!bandsSupported||length<8||length>2097152)||kind==11&&(length<8||length>2100000)||kind==10&&length!=5||kind==9&&(length<8||length>2097152)||kind==8&&length<8||kind==7&&length!=1||kind==6&&length!=3||kind==5&&length>6291456||length<1||kind==3&&length>72||kind==1&&(length>9600||length.isOdd)||kind==2&&length!=4&&length!=8)throw StateError('invalid packet');
      }
      int now()=>clock.elapsedMicroseconds;
      void readAhead()=>reader.prefetch(validatePacket,now);
      while(mounted){
        wireReadStart=now();
        late final RelayPacket packet;
        try{packet=await reader.packet(validatePacket,now);}
        finally{
          if(probeStart>=0)probeWireWait+=max(0,now()-max(wireReadStart,probeStart));
          wireReadStart=-1;
        }
        var kind=packet.kind;
        var data=packet.data;
        final length=data.length;
        // Count from the first band header, never from the previous
        // frame (which would include an idle desktop or a credit wait).
        final headerUs=packet.headerUs,receivedUs=packet.receivedUs;
        if(!mounted)return;
        meter.bytes+=length+4;
        int? stripSlot;
        var freshStrip=true;
        if(kind==21){
          freshStrip=data.length!=1;
          if(!measuring)stripSlot=data[0];
          (kind,data)=strips.read(data);
          if(kind==13&&data[0]!=12)throw const FormatException('cached non-strip');
        }
        if(kind==13){(kind,data)=unpackRelay(data);}
        if(kind==19){
          if(data[0]!=1)throw const FormatException('discard');
          layers.discardBands();
          fused?.dispose();fused=null;
          if(measuring)endProbe(Msg.probeFail.text);
          bandRow=0;bandCost=0;bandBytes=0;frameTag=0;
          continue;
        }
        if(bandRow!=0&&kind!=12&&kind!=15&&kind!=17&&kind!=18&&kind!=20)throw const FormatException('interrupted bands');
        // Patches and atlases are applied in order to the same surface.
        // Only independent image or layout changes break the reference.
        if(kind==0||kind==3||kind==4)hasBandReference=false;
        if(kind==22){
          if(lastSurvey!=0&&ByteData.sublistView(data).getUint16(0)==lastSurvey){
            _bridge?.reportSurvey(data);
          }
          continue;
        }
        if(kind==16){
          measuring=probeStart>=0&&data[0]==probeId;
          quickTrial=measuring&&length==2&&data[1]==1;
          continue;
        }
        if(kind==14){
          frameTag=ByteData.sublistView(data).getUint16(0);
          continue;
        }
        if(kind==12||kind==15||kind==17||kind==18||kind==20){
          if(bandRow==0){
            usesPrior=false;
            bandHeaderUs=headerUs;bandBytes=0;bandReported=0;bandBaseRevision=layers.revision;firstPieceMs=receivedUs~/1000;
            if(measuring)probeFirst=(receivedUs-probeStart+999)~/1000;
          }
          bandBytes+=length+4;
          final watch=Stopwatch()..start();
          final y=ByteData.sublistView(data).getUint16(0);
          final w=config.width,h=config.height;
          final rebuild=textureShown||layoutChanged||picture?.width!=w||picture?.height!=h;
          if(kind!=12&&kind!=20)usesPrior=true;
          if(fused!=null&&(kind!=20||!freshStrip)){
            // A reused or differently encoded band needs the existing
            // ordered compositor. Transfer this validated run exactly once.
            final prefix=fused;fused=null;
            try{
              readAhead();
              final piece=await prefix.image();
              if(!mounted){piece.dispose();return;}
              layers.stageBand(piece,0,prefix.startRow,opaque:true);
            }finally{prefix.dispose();}
          }
          // A PNG/JPEG lead must not force each remaining independent RGB
          // strip through its own upload. Do not start another large surface
          // once a dependent patch or unchanged-strip marker is present.
          if(kind==20&&freshStrip&&(fused!=null||!usesPrior)){
            if(data.length<11)throw const FormatException('RGB length');
            final meta=ByteData.sublistView(data);
            final bw=meta.getUint16(2),bh=meta.getUint16(4);
            if(!validSize(bw,bh)||bw*bh>1500000)throw const FormatException('RGB dimensions');
            bandRow=nextBandRow(bandRow,y,w,h,bw,bh);
            fused??=RelayRgbaFrame(w,h,startRow:y);
            fused.append(y,bh,(dst,size)=>decodeInkInto(data,dst,size));
          }else if(kind==15){
            bandRow=reusedBandRow(ByteData.sublistView(data),bandRow,w,h,hasBandReference&&!rebuild);
          }else{
            final narrow=kind==17;
            final x=narrow?ByteData.sublistView(data).getUint16(2):0;
            if((narrow||kind==18)&&(!hasBandReference||rebuild||measuring))throw const FormatException('band base');
            if(kind==18&&data[2]!=137)throw const FormatException('mask');
            final cached=stripSlot==null?null:strips.restore(stripSlot);
            if(cached==null)readAhead();
            final piece=cached??(kind==20?await decodeInk(data,w,h):await decodeFrame(Uint8List.sublistView(data,narrow?4:2)));
            if(!mounted){piece.dispose();return;}
            try{
              if(narrow&&(x+piece.width>w||piece.width>w~/4+1))throw const FormatException('band width');
              bandRow=nextBandRow(bandRow,y,w,h,narrow?w:piece.width,piece.height);
            }catch(_){piece.dispose();rethrow;}
            if(stripSlot!=null&&cached==null)strips.remember(stripSlot,piece);
            layers.stageBand(piece,x,y,opaque:kind==20||kind==12&&data[2]==255&&data[3]==216);
          }
          if(reuseSupported&&adaptive&&!measuring&&bandRow!=0){
            final spanUs=clock.elapsedMicroseconds-bandHeaderUs;
            final early=timedBandProgress(y,bandRow,h,bandBytes,spanUs);
            final report=early!=0?early:compactTailProgress(y,bandRow,h,bandBytes,spanUs,bandReported);
            if(report>0){
              bandReported=report>>8;
              writeOp(12,0xfc00|bandReported,((report&255)<<8)|25);
            }
            final units=bandProgress(y,bandRow,h,bandBytes);
            if(units>0)writeOp(12,0xfd00|units,25);
          }
          if(bandRow==0){
            if(measuring)probeReceived=true;
            if(fused!=null){
              final complete=fused;fused=null;
              try{
                if(complete.rows!=h||usesPrior)throw const FormatException('incomplete RGB surface');
                // The native decoder already validated every byte. Return
                // transport credit while this final run is uploaded.
                send(0);
                readAhead();
                final decoded=await complete.image();
                if(!mounted){decoded.dispose();return;}
                if(complete.startRow==0){
                  picture=decoded;
                }else{
                  layers.stageBand(decoded,0,complete.startRow,opaque:true);
                  layers.commitBands(w,h,reuse:false);
                }
              }finally{complete.dispose();}
            }else{
              layers.commitBands(w,h,reuse:usesPrior);
              send(0);
            }
            lastJpeg=null;textureShown=false;
            hasBandReference=true;
            final manual=measuring;
            if(measuring){
              final start=probeStart,id=probeId,epoch=routeEpoch,bytes=bandBytes;
              final done=(clock.elapsedMicroseconds-start+999)~/1000;
              final received=(receivedUs-start+999)~/1000;
              final revision=layers.revision,before=layers.paintCount,prior=bandBaseRevision;
              measuring=false;
              // Leave the reader and ACK path free while waiting for Flutter.
              // Do not award a fast result to a discarded or superseded image.
              WidgetsBinding.instance.addPostFrameCallback((_){
                if(!mounted||!ready||start!=probeStart||id!=probeId)return;
                final submitted=(clock.elapsedMicroseconds-start+999)~/1000;
                final valid=epoch==routeEpoch&&revision!=prior&&layers.paintedAfter(revision,before)&&
                    pathKey(_bridge?.read())==samplePath;
                endProbe(valid
                  ? '$probeRoute · ${w}×$h · ${(bytes/1024).toStringAsFixed(1)} KiB\n${Msg.probeStages.text}\n$probeFirst / $received / $done / $submitted ms'
                  : Msg.probeFail.text,ms:valid?submitted:0,bytes:bytes);
                if(mounted&&monitor)setState((){});
              });
              WidgetsBinding.instance.ensureVisualUpdate();
            }
            final sampled=meter.elapsed.elapsedMilliseconds>=1000;
            if(monitor){
              final span=(receivedUs-bandHeaderUs)/1000;
              lastFullFrame='${Msg.bandSpan.text} ${span.toStringAsFixed(1)} ms · ${(bandBytes/1024).toStringAsFixed(1)} KiB';
            }
            if(!manual)noteTransfer((receivedUs-bandHeaderUs)~/1000);
            frameSubmitted(priorRevision:bandBaseRevision,firstMs:firstPieceMs,receivedMs:receivedUs~/1000,manual:manual,
              series:manual||!monitor?null:'$samplePath · ${w}×$h · JPEG #$quality');
            bandCost+=watch.elapsedMicroseconds;
            meter.frame(bandCost/1000);
            bandCost=0;
            if(monitor&&sampled&&!rebuild&&!layoutChanged&&unread==shownUnread)setState((){});
          }else{bandCost+=watch.elapsedMicroseconds;}
          if(bandRow==0&&(rebuild||layoutChanged||unread!=shownUnread)){
            setState((){layoutChanged=false;shownUnread=unread;});
          }
          continue;
        }
        if(kind==10){
          if(!arrowSupported||data[0]>1)throw const FormatException('pointer');
          final cursorData=ByteData.sublistView(data);
          arrow.value=data[0]==0?null:Offset(cursorData.getUint16(1)/65535,cursorData.getUint16(3)/65535);
          continue;
        }
        if(kind==7){
          if(picture==null||data[0]!=0)throw FormatException('repeat');
          if(clip!=null&&lastJpeg!=null&&picture!=null&&!clip!.add(lastJpeg!,picture!.width,picture!.height))saveClip();
          if(meter.elapsed.elapsedMilliseconds>=1000){
            meter.sample();if(monitor)setState((){});
          }
          send(0);continue;
        }
        if(kind==6){
          applyEditReply(ByteData.sublistView(data).getUint16(0),data[2]);
          continue;
        }
        if(kind==5){
          if(!channel)throw FormatException('channel');
          final item=jsonDecode(utf8.decode(data)) as Map<String,dynamic>;
          if(item['Text'] is String && item['Text'].length<=8192 || item['Name'] is String && item['Name'].length<=512 && item['Data'] is String){
            item.remove('mine');messages.add(item);_trim(messages);unread++;
          }
          continue;
        }
        if(kind==3){
          layoutChanged=true;
          channel=data.length>=8&&(data[7]&2)!=0;
          if(!config.readLayout(data))throw FormatException('screen');
          inputTags=data[7]&64!=0;
          bandsSupported=data[7]&16!=0;
          pngSupported=bandsSupported&&data[7]&32!=0;
          reuseSupported=pngSupported&&data[7]&128!=0;
          if(!arrowSupported&&data[7]&4!=0){
            arrowSupported=true;scrollSupported=data[7]&8!=0;syncOptions();
          }
          continue;
        }
        if(kind==2){
          enhanced=true;
          if(data.length==8){
            final stats=ByteData.sublistView(data);
            capturePeak=stats.getUint16(4);gatePeak=stats.getUint16(6);
          }else{capturePeak=null;gatePeak=null;}
          final rtt=probes.finish(ByteData.sublistView(data).getUint16(2),clock.elapsedMilliseconds);
          if(scrollSupported&&meter.elapsed.elapsedMilliseconds>=1000){
            meter.sample();if(monitor)setState((){});
          }
          if(rtt!=null){
            meter.rtt=rtt;
            // Detect queueing even when the first byte is late but the remaining bands arrive quickly.
            if(frameCapable&&lineTicket==0&&rtt>=180){
              // Start an idle comparison on the first severely delayed session
              // reply corroborated by a slow relay probe. Keep the ordinary
              // three-reply filter for isolated queueing spikes.
              final pathMs=_bridge?.read()?['PathMS'];
              final detour=rtt>=500&&pathMs is int&&pathMs>=300;
              if(detour||++slowReplies>=3){slowReplies=0;scheduleRouteCheck();}
            }else{slowReplies=0;}
            if(listen&&data[1]<=3)soundStatus=data[1];
          }
          continue;
        }
        if(kind==1){
          if(listen&&!await _play(data)){
            listen=false;soundStatus=3;syncOptions();_play(null);
          }
          continue;
        }
        if(kind==0&&picture!=null&&clip==null&&!config.hardware&&reader.hasFullJpeg){
          frameTag=0;send(0);continue;
        }
        final watch=Stopwatch()..start();
        final priorRevision=layers.revision;
        ui.Image? image;
        if(kind==8||kind==9||kind==11){
          // Return transport credit as soon as all bytes arrive. The
          // single reader still applies dependent updates strictly in order.
          if(scrollSupported)send(0);
          readAhead();
          if(kind!=8){await mergeAtlas(data,scroll:kind==11);}else{await mergePatch(data);}
          if(!mounted)return;
          lastJpeg=null;
          present(watch,priorRevision:priorRevision,credited:scrollSupported,packet:packet);
          continue;
        }else if(kind==4){
          frameTag=0;
          jpegWait=0;
          if(config.hardware){
            readAhead();
            try{image=await hw.decode(data,config.width,config.height);}
            catch(_){if(mounted&&config.hardware)fallback();}
          }
          if(!mounted){image?.dispose();return;}
          if(image==null){if(hw.visible&&(layoutChanged||!textureShown||monitor&&meter.elapsed.elapsedMilliseconds>=1000||unread!=shownUnread)){
              setState((){textureShown=true;layoutChanged=false;shownUnread=unread;});
            }
            meter.frame(watch.elapsedMicroseconds/1000);send(0);continue;}
        }else{
          if(config.hardware && ++jpegWait>=15)fallback();
          readAhead();
          image=await decodeFrame(data);
          if(mounted){
            lastJpeg=data;
            if(clip!=null&&!clip!.add(data,image.width,image.height))saveClip();
          }
        }
        if(!mounted){image.dispose();return;}
        final rebuild=textureShown||picture?.width!=image.width||picture?.height!=image.height;
        textureShown=false;
        picture=image;
        present(watch,priorRevision:priorRevision,rebuild:rebuild,packet:kind==0?packet:null);
      }
    }catch(_){status=ready?Msg.disconnected.text:Msg.networkError.text;}
    finally{
      fused?.dispose();
      strips.dispose();softwareDecoder.close();
      if(mounted){saveClip();if(full)fullscreen(false);}hw.close();ping?.cancel();trialPoll?.cancel();if(mounted)_play(null);socket?.destroy();ready=false;unawaited(packets?.close());
      if(mounted){layers.discardBands();setState((){picture=null;});}
    }
  }
  Timer? moveTimer;
  (int,int)? queuedMove;
  int lastMoveUs=-10000;
  void flushMove(){
    moveTimer?.cancel();moveTimer=null;
    final pos=queuedMove;queuedMove=null;
    if(pos!=null&&mounted&&ready&&!zoom&&modeIndex!=3){
      lastMoveUs=clock.elapsedMicroseconds;
      writeOp(1,pos.$1,pos.$2);
    }
  }
  int lastLineInput=-1000;
  void send(int op,[int x=0,int y=0]){
    if(!ready || ((modeIndex==3||zoom)&&op!=0&&op!=10&&op!=11&&op!=12&&op!=9))return;
    if(((op>=2&&op<=7)||op==13||op==1&&dragging)&&clock.elapsedMilliseconds-lastLineInput>=250){
      lastLineInput=clock.elapsedMilliseconds;
      _bridge?.line(-5);
    }
    // Send the leading event immediately. Only merge unpressed absolute
    // movement, never drawing strokes, wheel events or button transitions.
    if(op==1&&!dragging){
      queuedMove=(x,y);
      final wait=8000-(clock.elapsedMicroseconds-lastMoveUs);
      if(wait<=0){flushMove();}else{moveTimer??=Timer(Duration(microseconds:wait),flushMove);}
      return;
    }
    if(op>=1&&op<=9&&queuedMove!=null)flushMove();
    writeOp(op,x,y);
  }
  // Flush synchronously, without waiting for a timer or a display frame.
  void emitOps(Uint8List data){socket?.add(data);}
  BytesBuilder? burst;
  void batchOps(VoidCallback action){
    if(burst!=null){action();return;}
    final bytes=BytesBuilder();
    burst=bytes;
    try{action();}finally{
      burst=null;
      if(bytes.isNotEmpty)emitOps(bytes.takeBytes());
    }
  }
  void writeOp(int op,int x,int y){
    final tag=inputTags&&(monitor||frameCapable&&samplePath.startsWith('Relay'))&&!config.hardware&&((op>=3&&op<=7)||op==13);
    final b=ByteData(tag?7:5)..setUint8(0,tag?(op|128):op)..setUint16(1,x&65535)..setUint16(3,y&65535);
    if(tag){
      nextTag=nextTag%65535+1;
      if(inputTimes.length>=128)inputTimes.remove(inputTimes.keys.first);
      inputTimes[nextTag]=clock.elapsedMilliseconds;
      b.setUint16(5,nextTag);
    }
    if(burst!=null){burst!.add(b.buffer.asUint8List());}
    else{emitOps(b.buffer.asUint8List());}
  }
  void applyEditReply(int token,int result){
    // A legacy positive reply only says an edit somewhere has focus.
    // Require a hit-tested response for this tap before changing the IME.
    if(!mounted||!ready||!mobileIme||token!=focusId||askedAt<0||
       clock.elapsedMilliseconds-askedAt>=1800||typing||pointer!=null||
       zoom||modeIndex==3||ModalRoute.of(context)?.isCurrent!=true||
       WidgetsBinding.instance.lifecycleState!=AppLifecycleState.resumed)return;
    invalidateFocus();
    if(result==3){
      if(!imeFocus.hasFocus)unawaited(typeText());
    }else if(result==2&&imeFocus.hasFocus){
      keys.requestFocus();
    }
  }
  Future<void> typeText({bool paste=false})async{
    if(!ready||typing||modeIndex==3||zoom)return;
    if(mobileIme&&!paste){
      invalidateFocus();
      if(!imeFocus.hasFocus){
        ime.value=_emptyInput;
        imeFocus.requestFocus();
      }else{
        SystemChannels.textInput.invokeMethod<void>('TextInput.show');
      }
      return;
    }
    invalidateFocus();typing=true;
    try{
    String value='';
    if(paste){
      value=(await Clipboard.getData('text/plain'))?.text??'';
      if(!mounted)return;
      if(value.length>1024)value=value.substring(0,1024);
    }
    if(Platform.isAndroid){
      if(value.isNotEmpty&&await showDialog<bool>(context:context,builder:(c)=>AlertDialog(
        title:Text(Msg.pasteText.text),scrollable:true,content:Text(value),
        actions:[TextButton(onPressed:()=>Navigator.pop(c,false),child:Text(Msg.cancel.text)),
          FilledButton(onPressed:()=>Navigator.pop(c,true),child:Text(Msg.pasteText.text))]))==true&&mounted){
        commitInput(value);
      }
      return;
    }
    final text=await showDialog<String>(context:context,builder:(c)=>AlertDialog(
      scrollable:true,title:Text(Msg.sendText.text),content:TextFormField(initialValue:value,autofocus:true,maxLength:1024,
        enableSuggestions:false,autocorrect:false,onFieldSubmitted:(s)=>Navigator.pop(c,s),onChanged:(v)=>value=v),
      actions:[TextButton(onPressed:()=>Navigator.pop(c),child:Text(Msg.cancel.text)),
        FilledButton(onPressed:()=>Navigator.pop(c,value),child:Text(Msg.send.text))]));
    if(!mounted||text==null)return;
    batchOps((){for(final unit in text.codeUnits){send(6,unit);}});
    }finally{typing=false;if(mounted)focusRemote();}
  }
  // The viewer moves the desktop anchor. Cancel its scale only around
  // the glyph hotspot so zoom and pan preserve the remote click position.
  Widget fixedPointer(ValueNotifier<Offset?> position,BoxConstraints size,Offset hotspot,Widget glyph){
    return IgnorePointer(child:ValueListenableBuilder<Offset?>(
      valueListenable:position,
      child:glyph,
      builder:(_,point,child){
        if(point==null)return const SizedBox.shrink();
        return Stack(clipBehavior:Clip.none,children:[
          Positioned(left:point.dx*size.maxWidth-hotspot.dx,top:point.dy*size.maxHeight-hotspot.dy,
            child:ValueListenableBuilder<Matrix4>(
              valueListenable:transform,
              child:child,
              builder:(_,matrix,icon)=>Transform.scale(
                scale:1/matrix.getMaxScaleOnAxis(),alignment:Alignment.topLeft,origin:hotspot,child:icon),
            )),
        ]);
      },
    ));
  }
  Widget desktop(ui.Image? img)=>Center(child:AspectRatio(aspectRatio:textureShown&&hw.id!=null&&hw.visible?hw.width/hw.height:img!.width/img.height,
    child:LayoutBuilder(builder:(context,size){
      Offset norm(Offset p)=>Offset(p.dx/size.maxWidth,p.dy/size.maxHeight);
      void point(int op,Offset p)=>send(op,(p.dx*65535).clamp(0,65535).round(),(p.dy*65535).clamp(0,65535).round());
      void act(int action,Offset pos,{bool ask=false}){
        if(action==4)return;
        if(action==3){typeText();return;}
        preview(pos);
        if(action==1){point(4,pos);return;}
        batchOps((){
          point(2,pos);point(3,pos);
          if(action==2){point(2,pos);point(3,pos);}
        });
        if(ask&&Platform.isAndroid&&_prefs['ime']==1){
          askedAt=clock.elapsedMilliseconds;send(16,focusId,1);
        }
      }
      return Listener(behavior:HitTestBehavior.opaque,
        onPointerSignal:(e){if(e is PointerScrollEvent)send(5,e.scrollDelta.dy>0?-120:120);},
        onPointerHover:(e){if(modeIndex==0){panEdge(e.position);point(1,norm(e.localPosition));}},
        onPointerDown:(e){
          if(modeIndex==3)return;
          invalidateFocus();if(!imeFocus.hasFocus)focusRemote();
          touches.add(e.pointer);fingers[e.pointer]=e.position;
          if(pointer!=null||multi){
            if(dragging){send(9);dragging=false;}
            if(multi||fingers.length!=2){intent=3;moved=true;}
            multi=true;
            if(fingers.length==2&&intent!=3){
              separation=(fingers.values.first-fingers.values.last).distance;
              startZoom=transform.value.getMaxScaleOnAxis();
              initialA=fingers.values.first;initialB=fingers.values.last;
              lastCenter=pivot=(initialA+initialB)/2;remainder=0;
            }
            return;
          }
          moved=false;multi=false;intent=0;startPoint=e.position;
          pan=e.kind==ui.PointerDeviceKind.touch&&_prefs['pan']==1&&transform.value.getMaxScaleOnAxis()>1.001;
          pressed=DateTime.now();origin=e.localPosition;
          if(!pan&&modeIndex==0&&e.kind==ui.PointerDeviceKind.touch)preview(norm(origin));
          if(e.buttons==2||rightNext){
            point(4,modeIndex==1?cursor:norm(origin));
            touches.remove(e.pointer);fingers.remove(e.pointer);setState(()=>rightNext=false);return;
          }
          pointer=e.pointer;
          if(modeIndex==0 && e.kind!=ui.PointerDeviceKind.touch){dragging=true;point(2,norm(origin));}
          if(!pan&&modeIndex==1&&lastTap!=null&&pressed.difference(lastTap!).inMilliseconds<320&&(origin-lastPos).distance<32){
            point(2,cursor);dragging=true;lastTap=null;
          }
        },
        onPointerMove:(e){
          if(!touches.contains(e.pointer))return;
          fingers[e.pointer]=e.position;
          if(multi){twoMove(size.biggest);return;}
          if(e.pointer!=pointer)return;
          final travel=e.position-startPoint;
          if(pan&&!dragging){
            if(!moved&&travel.distance<=6)return;
            if(!moved&&modeIndex==0&&DateTime.now().difference(pressed).inMilliseconds>500){
              dragging=true;point(2,norm(origin));
            }else{
              shift(moved?e.delta:travel,size.biggest);moved=true;return;
            }
          }
          if(travel.distance>5)moved=true;
          if(modeIndex==2){
            send(5,(e.localDelta.dy*6).round().clamp(-600,600).toInt());
          }else if(modeIndex==1){
            final p=cursor+norm(e.localDelta)*config.speed;
            cursor=Offset(p.dx.clamp(0.0,1.0).toDouble(),p.dy.clamp(0.0,1.0).toDouble());
            preview(cursor);point(1,cursor);
          }else{
            if(!dragging&&moved){dragging=true;point(2,norm(origin));}
            if(dragging){
              final pos=norm(e.localPosition);
              if(e.kind==ui.PointerDeviceKind.touch)preview(pos);
              point(1,pos);
            }
          }
        },
        onPointerUp:(e){
          touches.remove(e.pointer);fingers.remove(e.pointer);
          final duration=DateTime.now().difference(pressed).inMilliseconds;
          final pos=modeIndex==1?cursor:norm(e.localPosition);
          if(multi){
            if(touches.isEmpty){
              if(!moved&&intent==0&&duration<360)act(_prefs['pair']!,modeIndex==1?cursor:norm(origin));
              multi=false;pointer=null;lastTap=null;
            }
            return;
          }
          if(e.pointer!=pointer)return;
          if(dragging){point(3,pos);dragging=false;}
          else if(modeIndex!=2&&!moved){
            final action=_prefs[duration>500?'hold':'tap']!;
            act(action,pos,ask:duration<=500);
            if(action==0&&duration<=500){lastTap=DateTime.now();lastPos=origin;}
          }
          pointer=null;
        },
        onPointerCancel:(_)=>cancelGesture(),
        child:Stack(fit:StackFit.expand,children:[
          textureShown&&hw.id!=null&&hw.visible?Texture(textureId:hw.id!):RepaintBoundary(child:CustomPaint(painter:_DesktopPainter(layers),willChange:true)),
          if(!config.hide)fixedPointer(arrow,size,const Offset(1,1),
            const CustomPaint(key:ValueKey('remote-arrow'),size:ui.Size(16,22),painter:_ArrowPaint())),
          if(mobileIme)fixedPointer(pointerPreview,size,const Offset(8,8),
            Container(key:const ValueKey('touch-ring'),width:16,height:16,
              decoration:BoxDecoration(shape:BoxShape.circle,
                border:Border.all(color:Colors.cyanAccent,width:2),
                boxShadow:const [BoxShadow(color:Colors.black38,blurRadius:2)])))
        ]));
    })));
  @override Widget build(BuildContext context){
    final img=picture;
    final locked=modeIndex==3||zoom;
    return Scaffold(backgroundColor:Colors.black,appBar:full?null:AppBar(title:Text(widget.name,overflow:TextOverflow.ellipsis),actions:[
      IconButton(tooltip:Msg.sessionSettings.text,onPressed:options,icon:const Icon(Icons.tune)),
      if(mobileIme)IconButton(tooltip:Msg.landscapeMode.text,icon:const Icon(Icons.screen_rotation),
        onPressed:!ready?null:()=>setState(()=>fullscreen(true,landscape:true))),
      if(channel&&modeIndex!=3)IconButton(tooltip:Msg.chatFiles.text,icon:Badge(isLabelVisible:unread>0,child:const Icon(Icons.forum_outlined)),onPressed:(){
        cancelGesture();Navigator.push(context,MaterialPageRoute<void>(builder:(_)=>_Chat(remote:this)));
      }),
      if(!locked)IconButton(tooltip:Msg.input.text,onPressed:typeText,icon:const Icon(Icons.keyboard)),
      if(!locked)PopupMenuButton<int>(tooltip:Msg.toolbar.text,onSelected:(v){
        if(v==1001){typeText(paste:true);}
        else if(v>2000){send(13,v-2000);}
        else if(v==1000){setState(()=>rightNext=true);}else{send(7,v);}
      },itemBuilder:(_)=>[
        PopupMenuItem(value:1000,child:Text(Msg.rightClick.text)),
        PopupMenuItem(value:1001,child:Text(Msg.pasteText.text)),
        for(final k in 'ACVXZYS'.codeUnits) PopupMenuItem(value:2000+k,child:Text('Ctrl + ${String.fromCharCode(k)}')),
        const PopupMenuItem(value:2009,child:Text('Alt + Tab')),
        for(int i=1;i<=12;i++)PopupMenuItem(value:111+i,child:Text('F$i')),
        for(final e in {8:Msg.backspace.text,9:'Tab',13:Msg.enter.text,27:'Esc',37:'←',38:'↑',39:'→',40:'↓',46:Msg.remove.text}.entries)
          PopupMenuItem(value:e.key,child:Text(e.value))])
    ]),body:img==null&&!(textureShown&&hw.visible&&hw.id!=null)?Center(child:Text(status,style:const TextStyle(color:Colors.white))):
      Focus(focusNode:keys,autofocus:!desktopIme,onKeyEvent:onKey,child:Stack(fit:StackFit.expand,children:[
        InteractiveViewer(key:viewport,transformationController:transform,panEnabled:zoom,scaleEnabled:zoom,maxScale:5,
          child:IgnorePointer(ignoring:locked,child:desktop(img))),
        if(clip!=null)Positioned(bottom:12,right:12,child:SafeArea(child:FilledButton.icon(
          style:FilledButton.styleFrom(backgroundColor:Colors.red.shade800),onPressed:saveClip,
          icon:const Icon(Icons.stop),label:Text('REC ${clip!.watch.elapsed.inSeconds}s')))),
        if((mobileIme||desktopIme)&&!locked)inputSurface(),
        if(full&&!Platform.isWindows)Positioned(right:8,top:8,child:SafeArea(child:Row(mainAxisSize:MainAxisSize.min,children:[
          if(!locked&&Platform.isAndroid)IconButton.filledTonal(onPressed:typeText,icon:const Icon(Icons.keyboard)),
          IconButton.filledTonal(onPressed:options,icon:const Icon(Icons.tune)),
          IconButton.filledTonal(onPressed:()=>setState(()=>fullscreen(false)),icon:const Icon(Icons.fullscreen_exit))]))),
        if(monitor||locked||rightNext)Positioned(left:6,top:6,right:6,child:IgnorePointer(child:Align(alignment:Alignment.topLeft,
          child:Container(padding:const EdgeInsets.all(7),color:monitor?monitorBackground(panelStyle):Colors.transparent,
            child:Text([
              if(zoom)Msg.zoomPan.text,
              if(modeIndex==3)Msg.watchOnly.text,
              if(rightNext)Msg.rightClick.text,
              if(monitor)'${route.isEmpty?"":"$route  "}${hw.visible?hw.width:img?.width}×${hw.visible?hw.height:img?.height}  ${hw.visible?'H.264 GPU':'JPEG'}   ${meter.fps} FPS   ${meter.rate} Mbps',
              if(monitor)'${textureShown&&hw.id!=null?Msg.submitTime.text:Msg.frameTime.text} ${meter.decode} ms   ${Msg.roundTrip.text} ${meter.rtt<0?"–":meter.rtt} ms',
              if(monitor&&lastFullFrame.isNotEmpty)lastFullFrame,
              if(monitor&&feedbackMs.isNotEmpty)feedbackLabel(),
              if(monitor&&missedPaints>0)'${Msg.frameMissed.text} $missedPaints',
              if(monitor&&capturePeak!=null)'${Msg.capturePeak.text} $capturePeak ms   ${Msg.gatePeak.text} $gatePeak ms',
            ].join('\n'),style:monitor?monitorStyle(panelStyle):monitorStyle(_standard)))))),
        if(Platform.isWindows)sessionBar(),
      ])));
  }
}
