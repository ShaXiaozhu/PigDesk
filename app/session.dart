part of 'main.dart';

Uint8List _jpegPixels(Uint8List data){
  final img=raster.decodeJpg(data);
  if(img==null||img.width>1920||img.height>1920)throw FormatException('jpeg');
  return img.getBytes(order:raster.ChannelOrder.rgba);
}

Future<ui.Image> _pixels(ui.ImageDescriptor meta,Uint8List data)async{
  final raw=await compute(_jpegPixels,data);
  if(raw.length!=meta.width*meta.height*4)throw FormatException('dimensions');
  final done=Completer<ui.Image>();
  ui.decodeImageFromPixels(raw,meta.width,meta.height,ui.PixelFormat.rgba8888,done.complete);
  return done.future;
}

const _soundChannel=MethodChannel('pigdesk/sound');
Future<bool> _play(Uint8List? data)async{
  try{
    if(Platform.isAndroid){
      return await _soundChannel.invokeMethod<bool>(data==null?'stop':'write',data)??false;
    }
    if(data==null)return _bridge?.audio(nullptr,0)==1;
    final p=malloc<Uint8>(data.length);
    try{p.asTypedList(data.length).setAll(0,data);return _bridge!.audio(p,data.length)==1;}
    finally{malloc.free(p);}
  }catch(_){return false;}
}

class _Meter{
  final elapsed=Stopwatch()..start();
  int bytes=0,frames=0,ms=0,rtt=-1;
  String fps='–',rate='–',decode='–';
  void frame(int cost){
    frames++;ms+=cost;
    final t=elapsed.elapsedMilliseconds;
    if(t<1000)return;
    fps=(frames*1000/t).toStringAsFixed(1);
    rate=(bytes*8/t/1000).toStringAsFixed(2);
    decode=(ms/frames).toStringAsFixed(1);
    bytes=frames=ms=0;elapsed.reset();
  }
}

class _SessionMenu extends StatefulWidget{
  final _RemoteState host;
  const _SessionMenu(this.host);
  @override State<_SessionMenu> createState()=>_SessionMenuState();
}
class _SessionMenuState extends State<_SessionMenu>{
  late final Timer timer;
  @override void initState(){super.initState();timer=Timer.periodic(const Duration(milliseconds:500),(_){
    if(mounted)setState((){});
  });}
  @override void dispose(){timer.cancel();super.dispose();}
  @override Widget build(BuildContext context){
    final h=widget.host;
    void change(VoidCallback action){
      if(!h.mounted)return;
      h.updateOptions(action);setState((){});
    }
    Widget choices(Msg name,List<String> labels,int index,ValueChanged<int> select)=>
      Padding(padding:const EdgeInsets.symmetric(vertical:8),child:Column(crossAxisAlignment:CrossAxisAlignment.start,children:[
        Text(name.text,style:Theme.of(context).textTheme.titleSmall),
        Wrap(spacing:7,children:[for(int i=0;i<labels.length;i++)
          ChoiceChip(label:Text(labels[i]),selected:index==i,onSelected:(_)=>change(()=>select(i)))])
      ]));
    return SafeArea(child:SingleChildScrollView(padding:const EdgeInsets.fromLTRB(20,8,20,24),
      child:Column(mainAxisSize:MainAxisSize.min,crossAxisAlignment:CrossAxisAlignment.stretch,children:[
        Row(children:[Expanded(child:Text(Msg.sessionSettings.text,style:Theme.of(context).textTheme.titleLarge)),
          IconButton(icon:const Icon(Icons.close),onPressed:()=>Navigator.pop(context))]),
        choices(Msg.operation,[Msg.directTouch.text,Msg.trackpad.text,Msg.scroll.text,Msg.watchOnly.text],h.modeIndex,(v)=>h.modeIndex=v),
        if(h.modeIndex==1)Text(Msg.trackHelp.text),
        choices(Msg.quality,[
          '${Msg.economy.text} · 960 / 15 FPS','${Msg.balanced.text} · 1280 / 18 FPS',
          '${Msg.sharp.text} · 1920 / 24 FPS','${Msg.smooth.text} · 1280 / 30 FPS'
        ],h.quality,(v){h.quality=v;h.syncOptions();}),
        if(!h.enhanced)Text(Msg.oldHost.text),
        choices(Msg.decoding,[Msg.engine.text,Msg.software.text],h.software?1:0,(v)=>h.software=v==1),
        SwitchListTile(contentPadding:EdgeInsets.zero,title:Text(Msg.listen.text),
          subtitle:h.soundStatus==0?null:Text([Msg.listen,Msg.soundReady,Msg.soundDisabled,Msg.soundError][h.soundStatus].text),
          value:h.listen,onChanged:(v)=>change((){
            h.listen=v;h.soundStatus=0;if(!v)_play(null);h.syncOptions();
          })),
        SwitchListTile(contentPadding:EdgeInsets.zero,title:Text(Msg.monitoring.text),value:h.monitor,
          onChanged:(v)=>change(()=>h.monitor=v)),
        SwitchListTile(contentPadding:EdgeInsets.zero,title:Text(Msg.zoomPan.text),value:h.zoom,
          onChanged:(v)=>change(()=>h.zoom=v)),
        TextButton(onPressed:()=>change((){h.transform.value=Matrix4.identity();h.zoom=false;}),child:Text(Msg.restoreView.text)),
      ])));
  }
}
