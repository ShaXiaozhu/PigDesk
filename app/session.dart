part of 'main.dart';

Uint8List _jpegPixels(Uint8List data){
  final img=data.isNotEmpty&&data.first==137?raster.decodePng(data):raster.decodeJpg(data);
  if(img==null||img.width>3840||img.height>3840||img.width*img.height>8294400)throw FormatException('jpeg');
  return img.getBytes(order:raster.ChannelOrder.rgba);
}

// Decode on one warmed session worker rather than creating a Dart
// isolate for each JPEG/PNG strip. Transfer pixel buffers back without
// copying the full RGBA image on message delivery. The ordered reader
// submits at most one decode, and all ports are closed with the session.
void _softwareWorker(SendPort parent){
  final requests=ReceivePort();
  parent.send(requests.sendPort);
  requests.listen((message){
    if(message is! TransferableTypedData)return;
    try{
      final raw=_jpegPixels(message.materialize().asUint8List());
      parent.send(TransferableTypedData.fromList([raw]));
    }catch(_){parent.send('invalid image');}
  });
}
class SoftwareFrameDecoder {
  Isolate? _worker;
  ReceivePort? _replies;
  Completer<SendPort>? _ready;
  Completer<Uint8List>? _pending;
  bool _closed=false;
  int starts=0;
  Future<SendPort> _start(){
    if(_closed)return Future.error(StateError('decoder closed'));
    if(_ready!=null)return _ready!.future;
    final ready=_ready=Completer<SendPort>();
    final replies=_replies=ReceivePort();
    replies.listen((message){
      if(_closed)return;
      if(message is SendPort&&!ready.isCompleted){ready.complete(message);return;}
      if(message is TransferableTypedData||message is String){
        final pending=_pending;_pending=null;
        if(pending==null)return;
        if(message is TransferableTypedData){
          pending.complete(message.materialize().asUint8List());
        }else{pending.completeError(const FormatException('invalid image'));}
        return;
      }
      // Isolate exit or an unexpected uncaught worker error.
      close();
    });
    starts++;
    unawaited(Isolate.spawn(_softwareWorker,replies.sendPort,onError:replies.sendPort,
      onExit:replies.sendPort,errorsAreFatal:true).then<void>((worker){
        if(_closed){worker.kill(priority:Isolate.immediate);}else{_worker=worker;}
      },onError:(Object error,StackTrace stack){close();}));
    return ready.future;
  }
  Future<void> warm()async{
    try{await _start().timeout(const Duration(seconds:6));}catch(_){close();}
  }
  Future<Uint8List> decode(Uint8List data)async{
    final SendPort worker;
    try{worker=await _start().timeout(const Duration(seconds:6));}catch(_){close();rethrow;}
    if(_closed||_pending!=null)throw StateError('decoder unavailable');
    final transfer=TransferableTypedData.fromList([data]);
    final pending=_pending=Completer<Uint8List>();
    try{worker.send(transfer);}catch(_){_pending=null;rethrow;}
    try{return await pending.future.timeout(const Duration(seconds:20));}
    on TimeoutException{close();rethrow;}
  }
  void close(){
    if(_closed)return;
    _closed=true;
    final ready=_ready;
    if(ready!=null&&!ready.isCompleted)ready.completeError(StateError('decoder closed'));
    final pending=_pending;_pending=null;
    pending?.completeError(StateError('decoder closed'));
    _replies?.close();_replies=null;
    _worker?.kill(priority:Isolate.immediate);_worker=null;
  }
}
Future<ui.Image> _pixels(ui.ImageDescriptor meta,Uint8List data,SoftwareFrameDecoder decoder)async{
  final raw=await decoder.decode(data);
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
  int bytes=0,frames=0,rtt=-1;
  double ms=0;
  String fps='–',rate='–',decode='–';
  void frame(double cost){
    frames++;ms+=cost;
    sample();
  }
  void sample(){
    final t=elapsed.elapsedMilliseconds;
    if(t<1000)return;
    fps=(frames*1000/t).toStringAsFixed(1);
    rate=(bytes*8/t/1000).toStringAsFixed(2);
    decode=frames==0?'–':(ms/frames).toStringAsFixed(1);
    bytes=frames=0;ms=0;elapsed.reset();
  }
}

class _SessionMenu extends StatefulWidget{
  final _RemoteState host;
  const _SessionMenu(this.host);
  @override State<_SessionMenu> createState()=>_SessionMenuState();
}
class _SessionMenuState extends State<_SessionMenu>{
  bool lineRejected=false;
  Widget linesPanel(){
    final s=_bridge?.read()??<String,dynamic>{};
    final rows=List<dynamic>.of((s['Lines'] as List?)??const []);
    if(s['Comparing']!=true&&rows.any((r)=>r['FrameMS']>0)){
      int cost(dynamic r)=>r['FrameMS']>0?(r['Cost'] as int):1000000+(r['MS']>0?r['MS'] as int:99999);
      rows.sort((a,b){
        bool target(dynamic r)=>r['FrameMS']>0&&r['FrameMS']<=50&&r['Samples']>=4;
        if(target(a)!=target(b))return target(a)?-1:1;
        return cost(a).compareTo(cost(b));
      });
    }
    final busy=s['LineBusy']==true;
    final comparing=s['Comparing']==true;
    final done=rows.where((r)=>r['MS']!=0).length;
    final notice=s['LineNotice'];
    final manual=s['ManualLine']??0;
    final pref=s['PreferredLine']??0;
    final home=s['HomeDERP']??'';
    final actual=s['Route']=='Direct'?Msg.direct.text:s['Route']=='Relay'?Msg.relay.text:Msg.pending.text;
    final path=s['PathMS']??0;
    void run(int cmd){
      final ok=_bridge?.line(cmd)==1;
      setState((){lineRejected=!ok;});
    }
    return ExpansionTile(tilePadding:EdgeInsets.zero,leading:const Icon(Icons.alt_route),
      title:Text(Msg.linesTitle.text),
      subtitle:Text('$actual · ${manual==0?Msg.linesAuto.text:Msg.linesManual.text}${pref==0?"":" #$pref"}'),
      expandedCrossAxisAlignment:CrossAxisAlignment.stretch,
      children:[
        Text('${Msg.lineHome.text} ${home==""?"–":home} · ${Msg.pathProbe.text} ${path>0?"$path ms":"–"}'),
        Text(Msg.linesHint.text,style:Theme.of(context).textTheme.bodySmall),
        Wrap(spacing:8,children:[
          TextButton(onPressed:busy?null:()=>run(-1),child:Text(Msg.linesFetch.text)),
          TextButton(onPressed:busy?null:()=>run(-2),child:Text(Msg.linesTest.text)),
          ActionChip(avatar:manual==0?const Icon(Icons.check,size:16):null,label:Text(Msg.linesAuto.text),
            onPressed:busy?null:()=>run(0)),
        ]),
        if(busy)...[
          LinearProgressIndicator(value:rows.isEmpty?null:done/rows.length),
          Text('${Msg.linesTest.text} · $done / ${rows.length}'),
        ],
        if(comparing)...[
          const LinearProgressIndicator(),
          Text('${Msg.frameScore.text} · ${s["LineTried"]} / ${s["LineTotal"]}'),
          Text(Msg.frameCompare.text),
        ],
        if(!busy&&rows.isNotEmpty&&done>0&&!rows.any((r)=>r['MS']>0))Text(Msg.noHttps.text),
        if(!busy&&!comparing&&notice=='unsupported')Text(Msg.noFrame.text),
        if(!busy&&!comparing&&notice=='unchanged')Text(Msg.noSwitch.text),
        if(!busy&&!comparing&&notice=='compared')Text(Msg.frameCompared.text),
        if(!busy&&!comparing&&notice=='recovered')Text(Msg.frameRecovered.text),
        if(!busy&&!comparing&&notice=='stalled')Text(Msg.frameStalled.text),
        if(lineRejected||s['LineError']==true)Text(notice=='map'?Msg.lineMapError.text:notice=='switch'?Msg.lineSwitchError.text:Msg.linesFailed.text,style:TextStyle(color:Theme.of(context).colorScheme.error)),
        if(rows.isNotEmpty)SizedBox(height:min(280.0,rows.length*66.0),child:ListView.builder(
          primary:false,itemCount:rows.length,itemBuilder:(_,i){
            final r=rows[i];
            final int ms=r['MS'];
            return ListTile(contentPadding:EdgeInsets.zero,dense:true,
              title:Text("${r['Name']} · ${r['Code']} #${r['ID']}"),
              subtitle:Text([
                if(home==r['Code'])Msg.lineHome.text,
                "HTTPS ${ms<0?Msg.lineTimeout.text:ms==0?'–':'$ms ms'}",
                if(r['FirstMS']>0)"${Msg.firstBand.text} ${r['FirstMS']} ms",
                if(r['Samples']==4&&r['FrameMS']>0&&r['FrameMS']<=50)'4/4 ≤ 50 ms',
                if(r['FrameMS']>0)"${Msg.frameScore.text} ${r['FrameMS']} ms · Δ ${r['Jitter']} ms",
              ].join(' · ')),
              selected:pref==r['ID'],leading:Icon(pref==r['ID']?Icons.radio_button_checked:Icons.radio_button_off),
              trailing:Text("×${r['Nodes']}"),
              onTap:busy?null:()=>run(r['ID'] as int));
          })),
      ]);
  }
  late final Timer timer;
  Future<void> custom()async{
    final h=widget.host,c=h.config;
    int w=c.w,v=c.h,f=c.fps;
    final ok=await showDialog<bool>(context:context,builder:(d)=>StatefulBuilder(builder:(d,update){
      Widget field(String label,int value,ValueChanged<int> write)=>TextFormField(initialValue:'$value',
        keyboardType:TextInputType.number,decoration:InputDecoration(labelText:label),
        onChanged:(s)=>update(()=>write(int.tryParse(s)??0)));
      return AlertDialog(scrollable:true,title:Text(Msg.customSize.text),content:Column(mainAxisSize:MainAxisSize.min,children:[
        Text(Msg.sizeHelp.text),field('W · px',w,(x)=>w=x),field('H · px',v,(x)=>v=x),field('FPS',f,(x)=>f=x)]),
        actions:[TextButton(onPressed:()=>Navigator.pop(d),child:Text(Msg.cancel.text)),
          FilledButton(onPressed:validProfile(w,v,f)?()=>Navigator.pop(d,true):null,child:Text(Msg.save.text))]);
    }));
    if(ok==true&&mounted&&h.mounted){
      h.updateOptions((){c.w=w;c.h=v;c.fps=f;c.custom=true;h.syncOptions();});
      setState((){});
    }
  }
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
        if(_bridge!=null)linesPanel(),
        choices(Msg.operation,[Msg.directTouch.text,Msg.trackpad.text,Msg.scroll.text,Msg.watchOnly.text],h.modeIndex,(v)=>h.modeIndex=v),
        if(h.modeIndex==1)Text(Msg.trackHelp.text),
        if(Platform.isAndroid)...[
          OutlinedButton.icon(icon:const Icon(Icons.screen_rotation),label:Text(Msg.landscapeMode.text),onPressed:(){
            Navigator.pop(context);change(()=>h.fullscreen(true,landscape:true));
          }),
          TextButton.icon(icon:const Icon(Icons.gesture),label:Text(Msg.gestureSettings.text),onPressed:()async{
            await _settings(context,gestures:true);
            if(mounted)change((){});
          }),
          if(_prefs['pan']==1&&h.modeIndex==0)Text(Msg.panHelp.text),
        ]else Text(Msg.gestureHint.text),
        if(h.modeIndex==1)...[
          Text('${Msg.pointerSpeed.text} · ${h.config.speed.toStringAsFixed(1)}×'),
          Slider(min:.4,max:3,divisions:26,value:h.config.speed,onChanged:(v)=>change(()=>h.config.speed=v))],
        if(h.config.displays.isNotEmpty)choices(Msg.displayChoice,h.config.displays,h.config.screen,(i){
          h.config.screen=i;h.cursor=const Offset(.5,.5);h.transform.value=Matrix4.identity();h.syncOptions();}),
        choices(Msg.quality,[
          '${Msg.economy.text} · 960 / 15 FPS','${Msg.balanced.text} · 1280 / 30 FPS',
          '${Msg.sharp.text} · 1920 / 30 FPS','${Msg.smooth.text} · 1280 / 60 FPS'
        ],h.config.custom?-1:h.quality,(v){h.config.custom=false;h.quality=v;h.syncOptions();}),
        SwitchListTile(contentPadding:EdgeInsets.zero,title:Text(Msg.adaptive.text),
          subtitle:Text(Msg.adaptiveHint.text),value:h.adaptive,onChanged:(v)=>change((){h.adaptive=v;h.syncOptions();})),
        if(h.config.displays.isNotEmpty)ListTile(contentPadding:EdgeInsets.zero,title:Text(Msg.customSize.text),
          subtitle:h.config.custom?Text('${h.config.w} × ${h.config.h} · ${h.config.fps} FPS'):null,
          trailing:const Icon(Icons.tune),onTap:custom),
        if(!h.enhanced)Text(Msg.oldHost.text),
        if(h.clip==null)choices(Msg.decoding,[Msg.engine.text,Msg.software.text,if(h.config.displays.isNotEmpty)Msg.accel.text],
          h.config.hardware?2:h.software?1:0,(v){
            if(v!=2)h.hw.close();
            h.config.hardware=v==2;h.software=v==1;h.jpegWait=0;if(h.software)unawaited(h.softwareDecoder.warm());h.syncOptions();
          }),
        if(!h.config.hardware)Wrap(spacing:8,children:[
          TextButton.icon(onPressed:h.picture==null?null:h.snapshot,icon:const Icon(Icons.photo_camera),label:Text(Msg.snapshot.text)),
          TextButton.icon(onPressed:(){
            Navigator.pop(context);
            if(h.clip!=null){h.saveClip();}else{h.updateOptions((){h.clip=_Clip();h.syncOptions();});}
          },icon:const Icon(Icons.fiber_manual_record,color:Colors.red),label:Text(h.clip!=null?Msg.finishClip.text:Msg.startClip.text))
        ]),
        Text(Msg.clipLimits.text,style:Theme.of(context).textTheme.bodySmall),
        if(h.config.hardware)Text(h.hw.visible?'H.264 · GPU':Msg.verifying.text),
        if(h.config.displays.isNotEmpty)SwitchListTile(contentPadding:EdgeInsets.zero,title:Text(Msg.hidePointer.text),
          value:h.config.hide,onChanged:(v)=>change((){h.config.hide=v;h.syncOptions();})),
        SwitchListTile(contentPadding:EdgeInsets.zero,title:Text(Msg.immersive.text),value:h.full,onChanged:(v)=>change(()=>h.fullscreen(v))),
        SwitchListTile(contentPadding:EdgeInsets.zero,title:Text(Msg.listen.text),
          subtitle:h.soundStatus==0?null:Text([Msg.listen,Msg.soundReady,Msg.soundDisabled,Msg.soundError][h.soundStatus].text),
          value:h.listen,onChanged:(v)=>change((){
            h.listen=v;h.soundStatus=0;if(!v)_play(null);h.syncOptions();
          })),
        SwitchListTile(contentPadding:EdgeInsets.zero,title:Text(Msg.monitoring.text),value:h.monitor,
          onChanged:(v)=>change((){h.monitor=v;h.syncOptions();})),
        if(h.monitor)...[
          OutlinedButton.icon(onPressed:h.canMeasure?()=>change(h.requestFull):null,
            icon:const Icon(Icons.speed),label:Text(Msg.measureFull.text)),
          Text(Msg.probeHelp.text,style:Theme.of(context).textTheme.bodySmall),
          if(h.fullResult.isNotEmpty)SelectableText(h.fullResult),
          if(h.fullTimings.isNotEmpty)SelectableText(h.fullTimingsLabel()),
        ],
        if(h.monitor)_monitorControls(h.panelStyle,(k,n)=>change(()=>h.panelStyle[k]=n)),
        if(h.picture!=null||h.hw.visible)...[
          Text('${Msg.scaleView.text} · ${(h.transform.value.getMaxScaleOnAxis()*100).round()}%'),
          Slider(min:1,max:5,divisions:40,value:h.transform.value.getMaxScaleOnAxis().clamp(1.0,5.0).toDouble(),
            onChanged:(v)=>change(()=>h.setScale(v))),
          SwitchListTile(contentPadding:EdgeInsets.zero,title:Text(Msg.edgePan.text),value:h.follow,onChanged:(v)=>change(()=>h.follow=v))
        ],
        SwitchListTile(contentPadding:EdgeInsets.zero,title:Text(Msg.zoomPan.text),value:h.zoom,
          onChanged:(v)=>change(()=>h.zoom=v)),
        TextButton(onPressed:()=>change((){h.transform.value=Matrix4.identity();h.zoom=false;}),child:Text(Msg.restoreView.text)),
      ])));
  }
}
