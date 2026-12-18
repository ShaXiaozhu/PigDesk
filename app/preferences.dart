part of 'main.dart';

const _standard=<String,int>{
  'panel':0,'rgb':0,'bgAlpha':55,'textAlpha':100,'adaptive':1,'mode':0,'quality':1,'decode':0,'monitor':0,'listen':0,'speed':10,
  'tap':0,'hold':1,'pair':1,'pan':1,'pairPan':0,'reverse':0,'wheel':10,
  'pinch':1,'ime':1,'fps':0,'width':1920,'height':1080,
};
Map<String,int> _prefs=Map.of(_standard);
Map<String,int> _validatedPrefs(dynamic raw){
  final values=Map.of(_standard);
  if(raw is! Map)return values;
  const limits={'panel':1,'rgb':0xffffff,'bgAlpha':100,'textAlpha':100,'mode':3,'quality':3,'decode':2,'tap':4,'hold':4,'pair':4,'speed':30,'wheel':30};
  for(final k in limits.keys.followedBy(['adaptive','monitor','listen','pan','pairPan','reverse','pinch','ime'])){
    final v=raw[k];
    if(v is int&&v>=(k=='speed'||k=='wheel'?4:0)&&v<=(limits[k]??1))values[k]=v;
  }
  final w=raw['width'],h=raw['height'],f=raw['fps'];
  if(w is int&&h is int&&f is int&&validProfile(w,h,f)){
    values.addAll({'width':w,'height':h,'fps':f});
  }
  return values;
}
Future<File> _prefFile()async=>File((await _root()).path+'/preferences-v1.json');
Future<void> _loadPrefs()async{
  try{_prefs=_validatedPrefs(jsonDecode(await (await _prefFile()).readAsString()));}catch(_){}
}

Future<void> _settings(BuildContext context,{bool gestures=false})=>
  Navigator.push<void>(context,MaterialPageRoute(builder:(_)=>_Preferences(gestures)));

class _Preferences extends StatefulWidget{
  final bool gestures;
  const _Preferences(this.gestures);
  @override State<_Preferences> createState()=>_PreferencesState();
}
class _PreferencesState extends State<_Preferences>{
  final v=Map.of(_prefs);
  bool saving=false,custom=_prefs['fps']!=0;
  int revision=0;
  Future<void> save()async{
    if(saving)return;
    setState(()=>saving=true);
    try{
      final clean=_validatedPrefs(v);
      await (await _prefFile()).writeAsString(jsonEncode(clean),flush:true);
      _prefs=clean;
      if(mounted)Navigator.pop(context);
    }catch(_){
      if(!mounted)return;
      setState(()=>saving=false);
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content:Text(Msg.saveError.text)));
    }
  }
  @override Widget build(BuildContext context){
    Widget toggle(String k,Msg title,[Msg? help])=>SwitchListTile(contentPadding:EdgeInsets.zero,title:Text(title.text),
      subtitle:help==null?null:Text(help.text),value:v[k]==1,onChanged:(b)=>setState(()=>v[k]=b?1:0));
    Widget choose(String k,Msg title,List<Msg> items)=>DropdownButtonFormField<int>(
      decoration:InputDecoration(labelText:title.text),isExpanded:true,value:v[k],
      items:[for(int i=0;i<items.length;i++)DropdownMenuItem(value:i,child:Text(items[i].text))],
      onChanged:(i){if(i!=null)setState(()=>v[k]=i);});
    Widget rate(String k,Msg title)=>Column(crossAxisAlignment:CrossAxisAlignment.start,children:[
      Text('${title.text} · ${v[k]!/10}×'),Slider(min:4,max:30,divisions:26,value:v[k]!.toDouble(),onChanged:(x)=>setState(()=>v[k]=x.round()))]);
    Widget number(String k,String label)=>Expanded(child:TextFormField(initialValue:v[k].toString(),
      keyboardType:TextInputType.number,decoration:InputDecoration(labelText:label),onChanged:(s)=>setState(()=>v[k]=int.tryParse(s)??0)));
    const actions=[Msg.leftButton,Msg.rightButton,Msg.doubleButton,Msg.input,Msg.noAction];
    final valid=!custom||validProfile(v['width']!,v['height']!,v['fps']!);
    return Scaffold(appBar:AppBar(title:Text((widget.gestures?Msg.gestureSettings:Msg.preferences).text),
      actions:[TextButton(onPressed:valid&&!saving?save:null,child:Text(Msg.save.text))]),
      body:SafeArea(child:Center(child:ConstrainedBox(constraints:const BoxConstraints(maxWidth:650),
        child:SingleChildScrollView(key:ValueKey(revision),padding:const EdgeInsets.all(20),child:Column(
          crossAxisAlignment:CrossAxisAlignment.stretch,children:[
            if(!widget.gestures)...[
              Text(Msg.defaultsHint.text),
              choose('mode',Msg.operation,[Msg.directTouch,Msg.trackpad,Msg.scroll,Msg.watchOnly]),
              choose('quality',Msg.quality,[Msg.economy,Msg.balanced,Msg.sharp,Msg.smooth]),
              SwitchListTile(contentPadding:EdgeInsets.zero,title:Text(Msg.customSize.text),value:custom,
                onChanged:(b)=>setState((){custom=b;v['fps']=b?30:0;if(b){v['width']=1920;v['height']=1080;}})),
              if(custom)...[
                Row(children:[number('width','W · px'),number('height','H · px'),number('fps','FPS')]),
                Text(Msg.sizeHelp.text,style:TextStyle(color:valid?null:Theme.of(context).colorScheme.error))],
              choose('decode',Msg.decoding,[Msg.engine,Msg.software,Msg.accel]),
              toggle('adaptive',Msg.adaptive,Msg.adaptiveHint),
              toggle('monitor',Msg.monitoring),
              if(v['monitor']==1)_monitorControls(v,(k,n)=>setState(()=>v[k]=n)),
              toggle('listen',Msg.listen),
              rate('speed',Msg.pointerSpeed),
            ],
            if(Platform.isAndroid||widget.gestures)...[
              const Divider(),Text(Msg.gestureSettings.text,style:Theme.of(context).textTheme.titleMedium),
              choose('tap',Msg.singleTap,actions),choose('hold',Msg.holdTap,actions),choose('pair',Msg.pairTap,actions),
              toggle('pan',Msg.zoomSwipe,Msg.panHelp),toggle('pinch',Msg.pinchZoom),
              toggle('pairPan',Msg.pairPan),
              if(v['pairPan']==0)...[toggle('reverse',Msg.wheelReverse),rate('wheel',Msg.wheelSpeed)],
              toggle('ime',Msg.imeAuto,Msg.imeHint),
            ],
            OutlinedButton(onPressed:()=>setState((){
              for(final k in _standard.keys){
                if(!widget.gestures||const ['tap','hold','pair','pan','pairPan','pinch','ime','reverse','wheel'].contains(k))v[k]=_standard[k]!;
              }
              if(!widget.gestures)custom=false;revision++;
            }),child:Text(Msg.factoryDefaults.text))
          ]))))));
  }
}

Color monitorBackground(Map<String,int> values)=>values['panel']==1
  ?Color(values['rgb']!).withAlpha((values['bgAlpha']!*255/100).round()):Colors.transparent;

TextStyle monitorStyle(Map<String,int> values){
  final a=(values['textAlpha']!*255/100).round();
  return TextStyle(fontSize:12,color:Colors.white.withAlpha(a),
    shadows:[Shadow(color:Colors.black.withAlpha(a),blurRadius:2,offset:const Offset(0,1))]);
}

Widget _monitorControls(Map<String,int> v,void Function(String,int) change){
  Widget slider(String key,Msg title)=>Column(crossAxisAlignment:CrossAxisAlignment.start,children:[
    Text('${title.text}  ${v[key]}%'),
    Slider(value:v[key]!.toDouble(),max:100,divisions:100,
      label:'${v[key]}%',onChanged:(n)=>change(key,n.round())),
  ]);
  return Column(crossAxisAlignment:CrossAxisAlignment.stretch,children:[
    Container(padding:const EdgeInsets.all(10),decoration:const BoxDecoration(
      gradient:LinearGradient(colors:[Color(0xff546678),Color(0xffb3c5cc)])),
      child:Align(alignment:Alignment.centerLeft,child:Container(
        padding:const EdgeInsets.all(5),color:monitorBackground(v),
        child:Text('1920×1080   60 FPS   8 Mbps',style:monitorStyle(v))))),
    slider('textAlpha',Msg.textAlpha),
    SwitchListTile(contentPadding:EdgeInsets.zero,title:Text(Msg.monitorBg.text),
      value:v['panel']==1,onChanged:(b)=>change('panel',b?1:0)),
    if(v['panel']==1)...[
      Text(Msg.bgColor.text),
      Wrap(children:[for(final rgb in const [0,0x27364b,0x00575a,0x164183,0x60378a,0x922637,0x84501b,0xffffff])
        IconButton(tooltip:'#'+rgb.toRadixString(16).padLeft(6,'0'),
          onPressed:()=>change('rgb',rgb),icon:Container(width:30,height:30,
            decoration:BoxDecoration(shape:BoxShape.circle,color:Color(0xff000000|rgb),border:Border.all(color:Colors.grey)),
            child:v['rgb']==rgb?Icon(Icons.check,size:18,color:rgb==0xffffff?Colors.black:Colors.white):null))]),
      slider('bgAlpha',Msg.bgAlpha),
    ],
  ]);
}
