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

class _Reader {
  final StreamIterator<Uint8List> it;
  Uint8List chunk=Uint8List(0);
  int offset=0;
  _Reader(Socket socket):it=StreamIterator(socket.timeout(const Duration(seconds:25)));
  Future<Uint8List> take(int n)async{
    final bytes=Uint8List(n);
    int i=0;
    while(i<n){
      if(offset==chunk.length){
        if(!await it.moveNext()) throw StateError('closed');
        chunk=it.current;offset=0;
      }
      final size=min(n-i,chunk.length-offset);
      bytes.setRange(i,i+size,chunk,offset);
      i+=size;offset+=size;
    }
    return bytes;
  }
}

class _Remote extends StatefulWidget {
  final String local,password,name,ticket;
  const _Remote(this.local,this.password,this.name,this.ticket);
  @override State<_Remote> createState()=>_RemoteState();
}
class _RemoteState extends State<_Remote>{
  final keys=FocusNode();
  void onKey(KeyEvent e){
    if(!ready || modeIndex==3 || zoom || e is KeyUpEvent)return;
    final action={LogicalKeyboardKey.enter:13,LogicalKeyboardKey.tab:9,
      LogicalKeyboardKey.escape:27,LogicalKeyboardKey.backspace:8,
      LogicalKeyboardKey.delete:46,LogicalKeyboardKey.arrowLeft:37,
      LogicalKeyboardKey.arrowRight:39,LogicalKeyboardKey.arrowUp:38,
      LogicalKeyboardKey.arrowDown:40}[e.logicalKey];
    if(action!=null){send(7,action);return;}
    if(HardwareKeyboard.instance.isControlPressed || HardwareKeyboard.instance.isAltPressed)return;
    for(final unit in e.character?.codeUnits??const <int>[]){if(unit>=32)send(6,unit);}
  }
  Socket? socket;
  ui.Image? picture;
  String status=Msg.verifying.text;
  bool ready=false;
  int modeIndex=0,quality=1,soundStatus=0;
  bool software=false,listen=false,monitor=false,zoom=false,enhanced=false,rightNext=false;
  final transform=TransformationController();
  final meter=_Meter();
  final clock=Stopwatch()..start();
  Timer? ping;
  int stamp=0,lastPing=0;
  Offset cursor=const Offset(.5,.5),origin=Offset.zero;
  final touches=<int>{};
  bool moved=false,dragging=false,multi=false;
  DateTime pressed=DateTime.now();
  void syncOptions(){
    lastPing=clock.elapsedMilliseconds;
    stamp=stamp%65535+1;
    send(10,(quality<<8)|(listen?1:0),stamp);
  }
  void updateOptions(VoidCallback fn){
    cancelGesture();
    setState(fn);
  }
  void cancelGesture(){
    if(dragging)send(9);
    dragging=false;pointer=null;multi=false;touches.clear();rightNext=false;
  }
  void options()async{
    cancelGesture();
    await showModalBottomSheet<void>(context:context,isScrollControlled:true,useSafeArea:true,
      builder:(_)=>_SessionMenu(this));
    if(mounted)keys.requestFocus();
  }
  Future<ui.Image> decodeFrame(Uint8List data)async{
    final descriptor=await ui.ImmutableBuffer.fromUint8List(data);
    try{
      final meta=await ui.ImageDescriptor.encoded(descriptor);
      try{
        if(meta.width>1920||meta.height>1920)throw StateError('dimensions');
        if(software){
          try{return await _pixels(meta,data);}catch(_){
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
  @override void initState(){super.initState();run();}
  @override void dispose(){ping?.cancel();transform.dispose();_play(null);keys.dispose();socket?.destroy();picture?.dispose();super.dispose();}
  Future<void> run()async{
    try{
      final port=int.parse(widget.local.split(':').last);
      final s=await Socket.connect(InternetAddress.loopbackIPv4,port,timeout:const Duration(seconds:6));
      if(!mounted){s.destroy();return;}
      socket=s;s.setOption(SocketOption.tcpNoDelay,true);
      s.add(base64Decode(widget.ticket));
      final reader=_Reader(s);
      final mode=(await reader.take(1))[0];
      final challenge=await reader.take(48);
      if(!mounted)return;
      if(mode==0 && widget.password.isEmpty){
        s.add(challenge.sublist(16));
      }else if(mode==1 && widget.password.isNotEmpty){
        final key=_derive(widget.password,challenge.sublist(0,16));
        s.add(Hmac(sha256,key).convert(challenge).bytes);
      }else{throw StateError('access mode changed');}
      if((await reader.take(1))[0]!=1){status=Msg.refused.text;return;}
      if(!mounted)return;
      ready=true;
      syncOptions();
      ping=Timer.periodic(const Duration(seconds:2),(_)=>syncOptions());
      while(mounted){
        final header=ByteData.sublistView(await reader.take(4)).getUint32(0);
        final kind=header>>24,length=header&0xffffff;
        if(kind>2||length<1||length>4000000||kind==1&&(length>9600||length.isOdd)||kind==2&&length!=4)throw StateError('invalid packet');
        final data=await reader.take(length);
        if(!mounted)return;
        meter.bytes+=length+4;
        if(kind==2){
          enhanced=true;
          if(ByteData.sublistView(data).getUint16(2)==stamp){
            meter.rtt=clock.elapsedMilliseconds-lastPing;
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
        final watch=Stopwatch()..start();
        final image=await decodeFrame(data);
        if(!mounted){image.dispose();return;}
        meter.frame(watch.elapsedMilliseconds);
        final old=picture;
        setState(()=>picture=image);
        WidgetsBinding.instance.addPostFrameCallback((_){old?.dispose();});
        send(0);
      }
    }catch(_){status=ready?Msg.disconnected.text:Msg.networkError.text;}
    finally{
      ping?.cancel();if(mounted)_play(null);socket?.destroy();ready=false;
      if(mounted)setState((){picture?.dispose();picture=null;});
    }
  }
  void send(int op,[int x=0,int y=0]){
    if(!ready || ((modeIndex==3||zoom)&&op!=0&&op!=10&&op!=9))return;
    final b=ByteData(5)..setUint8(0,op)..setUint16(1,x&65535)..setUint16(3,y&65535);
    socket?.add(b.buffer.asUint8List());
  }
  Future<void> typeText()async{
    String value='';
    final text=await showDialog<String>(context:context,builder:(c)=>AlertDialog(
      title:Text(Msg.sendText.text),content:TextField(autofocus:true,maxLength:1024,onChanged:(v)=>value=v),
      actions:[TextButton(onPressed:()=>Navigator.pop(c),child:Text(Msg.cancel.text)),
        FilledButton(onPressed:()=>Navigator.pop(c,value),child:Text(Msg.send.text))]));
    if(!mounted||text==null)return;
    for(final unit in text.codeUnits){send(6,unit);}
  }
  Widget desktop(ui.Image img)=>Center(child:AspectRatio(aspectRatio:img.width/img.height,
    child:LayoutBuilder(builder:(context,size){
      Offset norm(Offset p)=>Offset(p.dx/size.maxWidth,p.dy/size.maxHeight);
      void point(int op,Offset p)=>send(op,(p.dx*65535).clamp(0,65535).round(),(p.dy*65535).clamp(0,65535).round());
      return Listener(behavior:HitTestBehavior.opaque,
        onPointerSignal:(e){if(e is PointerScrollEvent)send(5,e.scrollDelta.dy>0?-120:120);},
        onPointerHover:(e){if(modeIndex==0)point(1,norm(e.localPosition));},
        onPointerDown:(e){
          if(modeIndex==3)return;
          keys.requestFocus();
          touches.add(e.pointer);
          if(pointer!=null){multi=true;return;}
          moved=false;multi=false;
          pressed=DateTime.now();origin=e.localPosition;
          if(e.buttons==2||rightNext){
            point(4,modeIndex==1?cursor:norm(origin));
            setState(()=>rightNext=false);return;
          }
          pointer=e.pointer;
          if(modeIndex==0){dragging=true;point(2,norm(origin));}
        },
        onPointerMove:(e){
          if(e.pointer!=pointer)return;
          if((e.localPosition-origin).distance>5)moved=true;
          if(modeIndex==2||modeIndex==1&&touches.length>1){
            send(5,(e.localDelta.dy*6).round().clamp(-600,600).toInt());
          }else if(modeIndex==1){
            final p=cursor+norm(e.localDelta)*1.25;
            cursor=Offset(p.dx.clamp(0.0,1.0).toDouble(),p.dy.clamp(0.0,1.0).toDouble());
            point(1,cursor);
          }else{point(1,norm(e.localPosition));}
        },
        onPointerUp:(e){
          touches.remove(e.pointer);
          if(e.pointer!=pointer)return;
          if(dragging){point(3,norm(e.localPosition));dragging=false;}
          if(modeIndex==1&&!moved&&!multi){
            if(DateTime.now().difference(pressed).inMilliseconds>500){point(4,cursor);}
            else{point(2,cursor);point(3,cursor);}
          }
          pointer=null;
        },
        onPointerCancel:(_)=>cancelGesture(),
        child:RawImage(image:img,fit:BoxFit.fill));
    })));
  @override Widget build(BuildContext context){
    final img=picture;
    final locked=modeIndex==3||zoom;
    return Scaffold(backgroundColor:Colors.black,appBar:AppBar(title:Text(widget.name,overflow:TextOverflow.ellipsis),actions:[
      IconButton(tooltip:Msg.sessionSettings.text,onPressed:options,icon:const Icon(Icons.tune)),
      if(!locked)IconButton(tooltip:Msg.input.text,onPressed:typeText,icon:const Icon(Icons.keyboard)),
      if(!locked)PopupMenuButton<int>(tooltip:Msg.toolbar.text,onSelected:(v){
        if(v==1000){setState(()=>rightNext=true);}else{send(7,v);}
      },itemBuilder:(_)=>[
        PopupMenuItem(value:1000,child:Text(Msg.rightClick.text)),
        for(final e in {8:Msg.backspace.text,9:'Tab',13:Msg.enter.text,27:'Esc',37:'←',38:'↑',39:'→',40:'↓',46:Msg.remove.text}.entries)
          PopupMenuItem(value:e.key,child:Text(e.value))])
    ]),body:img==null?Center(child:Text(status,style:const TextStyle(color:Colors.white))):
      KeyboardListener(focusNode:keys,autofocus:true,onKeyEvent:onKey,child:Stack(fit:StackFit.expand,children:[
        InteractiveViewer(transformationController:transform,panEnabled:zoom,scaleEnabled:zoom,maxScale:5,
          child:IgnorePointer(ignoring:locked,child:desktop(img))),
        if(monitor||locked||rightNext)Positioned(left:6,top:6,right:6,child:IgnorePointer(child:Align(alignment:Alignment.topLeft,
          child:Container(padding:const EdgeInsets.all(7),color:Colors.black87,
            child:Text([
              if(zoom)Msg.zoomPan.text,
              if(modeIndex==3)Msg.watchOnly.text,
              if(rightNext)Msg.rightClick.text,
              if(monitor)'${img.width}×${img.height}   ${meter.fps} FPS   ${meter.rate} Mbps',
              if(monitor)'${Msg.frameTime.text} ${meter.decode} ms   ${Msg.roundTrip.text} ${meter.rtt<0?"–":meter.rtt} ms',
            ].join('\n'),style:const TextStyle(color:Colors.white,fontSize:12)))))),
      ])));
  }
}
