part of 'main.dart';

const _standard=<String,int>{
  'adaptive':1,'mode':0,'quality':1,'decode':0,'monitor':0,'listen':0,'speed':10,
  'tap':0,'hold':1,'pair':1,'pan':1,'pairPan':0,'reverse':0,'wheel':10,
  'pinch':1,'ime':1,'fps':0,'width':1920,'height':1080,
};
Map<String,int> _prefs=Map.of(_standard);
Map<String,int> _validatedPrefs(dynamic raw){
  final values=Map.of(_standard);
  if(raw is! Map)return values;
  const limits={'mode':3,'quality':3,'decode':2,'tap':4,'hold':4,'pair':4,'speed':30,'wheel':30};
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
              toggle('monitor',Msg.monitoring),toggle('listen',Msg.listen),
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
