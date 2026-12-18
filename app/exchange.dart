part of 'main.dart';

Future<void> _saveAs(BuildContext context,String name,Uint8List bytes)async{
  try{
    final path=await FilePicker.platform.saveFile(fileName:name,bytes:Platform.isAndroid?bytes:null);
    if(path==null)return;
    if(Platform.isWindows)await File(path).writeAsBytes(bytes,flush:true);
    if(context.mounted)ScaffoldMessenger.of(context).showSnackBar(SnackBar(content:Text(Msg.fileSaved.text)));
  }catch(_){
    if(context.mounted)ScaffoldMessenger.of(context).showSnackBar(SnackBar(content:Text(Msg.saveError.text)));
  }
}

String _exchange(int id,String payload){
  final bridge=_bridge;
  if(bridge==null)return '';
  final p=payload.toNativeUtf8();
  try{
    final out=bridge.post(id,p);
    if(out==nullptr)return '';
    try{return out.toDartString();}finally{bridge.free(out);}
  }finally{malloc.free(p);}
}

class _Chat extends StatefulWidget{
  final _RemoteState? remote;
  final int channel;
  const _Chat({this.remote,this.channel=0});
  @override State<_Chat> createState()=>_ChatState();
}
class _ChatState extends State<_Chat>{
  final input=TextEditingController();
  final hostMessages=<Map<String,dynamic>>[];
  List<Map<String,dynamic>> get history=>widget.remote?.messages??hostMessages;
  late final Timer timer;
  bool active=true;
  @override void initState(){
    super.initState();
    timer=Timer.periodic(const Duration(milliseconds:450),(_){
      if(!mounted)return;
      final remote=widget.remote;
      if(remote==null){
        active=_bridge?.read()['Channel']==widget.channel;
        if(active){
          final s=_exchange(widget.channel,'');
          if(s.isNotEmpty){history.add(jsonDecode(s) as Map<String,dynamic>);}
        }
      }else{
        active=remote.mounted&&remote.ready;
        remote.unread=0;
      }
      _trim(history);
      setState((){});
    });
  }
  @override void dispose(){timer.cancel();input.dispose();super.dispose();}
  void fail(){if(mounted)ScaffoldMessenger.of(context).showSnackBar(SnackBar(content:Text(Msg.exchangeError.text)));}
  void post(Map<String,dynamic> item){
    if(!mounted||!active)return;
    final raw=jsonEncode(item);
    final remote=widget.remote;
    if(remote==null){
      if(_exchange(widget.channel,raw)!='ok'){fail();return;}
    }else{
      if(!remote.ready||!remote.channel||remote.modeIndex==3){fail();return;}
      final data=utf8.encode(raw);
      final header=ByteData(5)..setUint8(0,15)..setUint32(1,data.length);
      remote.socket!.add(header.buffer.asUint8List());remote.socket!.add(data);
    }
    input.clear();
    setState((){history.add({...item,'mine':true});_trim(history);});
  }
  Future<void> file()async{
    try{
      final result=await FilePicker.platform.pickFiles(withData:false,allowMultiple:false);
      if(result==null||!mounted)return;
      final f=result.files.single;
      if(f.size<1||f.size>4194304||f.path==null||utf8.encode(f.name).length>512){fail();return;}
      final data=await File(f.path!).openRead(0,f.size).fold<BytesBuilder>(BytesBuilder(),(b,p)=>b..add(p));
      if(!mounted||data.length!=f.size){fail();return;}
      post({'Name':f.name,'Data':base64Encode(data.takeBytes())});
    }catch(_){fail();}
  }
  @override Widget build(BuildContext context)=>Scaffold(
    appBar:AppBar(title:Text(Msg.chatFiles.text)),
    body:SafeArea(child:Column(children:[
      Text(active?Msg.fileLimit.text:Msg.disconnected.text),
      Expanded(child:ListView.builder(reverse:true,itemCount:history.length,itemBuilder:(c,i){
        final item=history[history.length-1-i];
        final text=item['Text'] as String?;
        final name=(item['Name']??'').toString().replaceAll(RegExp(r'[^a-zA-Z0-9_.\-\u4e00-\u9fff]'),'_');
        return Card(child:ListTile(leading:Icon(item['mine']==true?Icons.north_east:Icons.south_west),
          title:SelectableText(text??name),
          trailing:text!=null?IconButton(icon:const Icon(Icons.copy),onPressed:()=>Clipboard.setData(ClipboardData(text:text))):
            IconButton(icon:const Icon(Icons.save_alt),onPressed:()async{
              try{await _saveAs(context,'PigDesk_$name${const {'jpg','jpeg','png','pdf','txt','mp4','zip','webp','mp3','avi'}.contains(name.split('.').last.toLowerCase())?'':'.bin'}',base64Decode(item['Data']));}catch(_){fail();}
            })));
      })),
      if(active)Row(children:[
        IconButton(icon:const Icon(Icons.attach_file),onPressed:file),
        Expanded(child:TextField(controller:input,maxLength:1024,minLines:1,maxLines:3)),
        IconButton(icon:const Icon(Icons.send),onPressed:(){if(input.text.trim().isNotEmpty)post({'Text':input.text});})
      ])
    ])));
}
void _trim(List<Map<String,dynamic>> messages){
  while(messages.length>60||messages.where((x)=>x['Data']!=null).length>3){messages.removeAt(0);}
}
