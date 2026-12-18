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
    if(!ready || e is KeyUpEvent)return;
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
  bool scroll=false;
  int? pointer;
  @override void initState(){super.initState();run();}
  @override void dispose(){keys.dispose();socket?.destroy();picture?.dispose();super.dispose();}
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
      ready=true;
      while(mounted){
        final length=ByteData.sublistView(await reader.take(4)).getUint32(0);
        if(length<1||length>4000000)throw StateError('invalid frame');
        final data=await reader.take(length);
        final descriptor=await ui.ImmutableBuffer.fromUint8List(data);
        final meta=await ui.ImageDescriptor.encoded(descriptor);
        try{
          if(meta.width>1280||meta.height>1280)throw StateError('dimensions');
          final codec=await meta.instantiateCodec();
          try{
            final image=(await codec.getNextFrame()).image;
            if(!mounted){image.dispose();return;}
            final old=picture;
            setState(()=>picture=image);
            WidgetsBinding.instance.addPostFrameCallback((_){old?.dispose();});
            send(0);
          }finally{codec.dispose();}
        }finally{meta.dispose();descriptor.dispose();}
      }
    }catch(_){status=ready?Msg.disconnected.text:Msg.networkError.text;}
    finally{
      socket?.destroy();ready=false;
      if(mounted)setState((){picture?.dispose();picture=null;});
    }
  }
  void send(int op,[int x=0,int y=0]){
    if(!ready)return;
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
  @override Widget build(BuildContext context){
    final img=picture;
    return Scaffold(backgroundColor:Colors.black,appBar:AppBar(title:Text(widget.name),actions:[
      IconButton(tooltip:Msg.scroll.text,onPressed:()=>setState(()=>scroll=!scroll),icon:Icon(scroll?Icons.swap_vert:Icons.touch_app)),
      IconButton(tooltip:Msg.input.text,onPressed:typeText,icon:const Icon(Icons.keyboard)),
      PopupMenuButton<int>(onSelected:(v)=>send(7,v),itemBuilder:(_)=>[
        for(final e in {8:Msg.backspace.text,9:'Tab',13:Msg.enter.text,27:'Esc',37:'←',38:'↑',39:'→',40:'↓',46:Msg.remove.text}.entries)
          PopupMenuItem(value:e.key,child:Text(e.value))])
    ]),body:Center(child:img==null?Text(status,style:const TextStyle(color:Colors.white)):
      AspectRatio(aspectRatio:img.width/img.height,child:LayoutBuilder(builder:(context,size){
        void point(int op,Offset p)=>send(op,(p.dx/size.maxWidth*65535).clamp(0,65535).round(),(p.dy/size.maxHeight*65535).clamp(0,65535).round());
        return KeyboardListener(focusNode:keys,autofocus:true,onKeyEvent:onKey,child:Listener(
          onPointerSignal:(e){if(e is PointerScrollEvent)send(5,e.scrollDelta.dy>0?-120:120);},
          onPointerHover:(e)=>point(1,e.localPosition),
          onPointerDown:(e){
            keys.requestFocus();
            if(pointer!=null)return;
            if(e.buttons==2){point(4,e.localPosition);return;}
            pointer=e.pointer;point(scroll?1:2,e.localPosition);
          },
          onPointerMove:(e){if(e.pointer==pointer){if(scroll){send(5,(e.delta.dy*5).round());}else{point(1,e.localPosition);}}},
          onPointerUp:(e){if(pointer==e.pointer){if(!scroll)point(3,e.localPosition);pointer=null;}},
          onPointerCancel:(e){if(pointer==e.pointer){send(9);pointer=null;}},
          child:RawImage(image:img,fit:BoxFit.fill)));
      }))));
  }
}
