import 'language.dart';
import 'package:file_picker/file_picker.dart';
import 'package:image/image.dart' as raster;
import 'package:flutter_localizations/flutter_localizations.dart';
import 'dart:async';
import 'dart:convert';
import 'dart:ffi';
import 'dart:io';
import 'dart:isolate';

import 'package:ffi/ffi.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart' show SystemChannels, DeviceOrientation, SystemChrome, SystemUiMode, Clipboard, ClipboardData, MethodChannel, KeyEvent, KeyUpEvent, LogicalKeyboardKey, HardwareKeyboard;
import 'package:path_provider/path_provider.dart';
import 'package:url_launcher/url_launcher.dart';

import 'package:qr_flutter/qr_flutter.dart';
import 'package:mobile_scanner/mobile_scanner.dart';

import 'dart:typed_data';
import 'dart:ui' as ui;
import 'dart:math';
import 'package:flutter/gestures.dart' show PointerScrollEvent;
import 'package:crypto/crypto.dart';
import 'pig_update.dart';
part 'remote.dart';
part 'preferences.dart';
part 'session.dart';
part 'video.dart';
part 'exchange.dart';
part 'record.dart';

// A QR contains a stable node identifier only. Never pass scanned text to
// connect(), a URL launcher or a network dialer.
String? matchDevice(String? code, Iterable<dynamic> peers) {
  if (code == null || !RegExp(r'^pigdesk:v1:[A-Za-z0-9_-]{1,128}$').hasMatch(code)) return null;
  final id = code.substring('pigdesk:v1:'.length);
  return peers.any((p) => p['ID'] == id) ? id : null;
}

class _Scan extends StatefulWidget {
  const _Scan();
  @override
  State<_Scan> createState() => _ScanState();
}

class _ScanState extends State<_Scan> {
  bool done=false;
  @override Widget build(BuildContext context)=>Scaffold(
    appBar:AppBar(title:Text(Msg.scanCode.text)),
    body: MobileScanner(onDetect:(capture){
      if(done || !mounted || capture.barcodes.isEmpty)return;
      final value=capture.barcodes.first.rawValue;
      if(value!=null){done=true;Navigator.pop(context,value);}
    }));
}

class _Bridge {
  final DynamicLibrary lib;
  _Bridge() : lib = Platform.isWindows
      ? DynamicLibrary.open('${File(Platform.resolvedExecutable).parent.path}\\pigdesk.dll')
      : DynamicLibrary.open('libpigdesk.so');

  late final post=lib.lookupFunction<Pointer<Utf8> Function(Int32,Pointer<Utf8>),Pointer<Utf8> Function(int,Pointer<Utf8>)>('PigExchange');
  late final allowSound=lib.lookupFunction<Void Function(Int32),void Function(int)>('PigAllowSound');
  late final audio=lib.lookupFunction<Int32 Function(Pointer<Uint8>,Int32),int Function(Pointer<Uint8>,int)>('PigAudio');
  late final derive=lib.lookupFunction<Pointer<Utf8> Function(Pointer<Utf8>,Pointer<Utf8>),Pointer<Utf8> Function(Pointer<Utf8>,Pointer<Utf8>)>('PigDerive');
  late final password=lib.lookupFunction<Int32 Function(Pointer<Utf8>),int Function(Pointer<Utf8>)>('PigPassword');
  void setKey(String key){
    final p=key.toNativeUtf8();
    try{if(password(p)!=1)throw StateError('key');}finally{malloc.free(p);}
  }
  late final edit = lib.lookupFunction<Int32 Function(Pointer<Utf8>),int Function(Pointer<Utf8>)>('PigEditDevice');
  late final logout = lib.lookupFunction<Void Function(), void Function()>('PigLogout');
  late final protect = lib.lookupFunction<Pointer<Utf8> Function(Pointer<Utf8>,Pointer<Utf8>,Int32),
      Pointer<Utf8> Function(Pointer<Utf8>,Pointer<Utf8>,int)>('PigProtect');
  late final mode = lib.lookupFunction<Void Function(Int32), void Function(int)>('PigMode');
  late final stop = lib.lookupFunction<Void Function(), void Function()>('PigStop');
  late final start = lib.lookupFunction<Int32 Function(Pointer<Utf8>, Int32),
      int Function(Pointer<Utf8>, int)>('PigStart');
  late final select = lib.lookupFunction<Int32 Function(Pointer<Utf8>),
      int Function(Pointer<Utf8>)>('PigSelect');
  late final ink=lib.lookupFunction<Int32 Function(Pointer<Uint8>,Int32,Pointer<Uint8>,Int32),
      int Function(Pointer<Uint8>,int,Pointer<Uint8>,int)>('PigInk');
  late final survey = lib.lookupFunction<Void Function(Pointer<Uint8>,Int32),
      void Function(Pointer<Uint8>,int)>('PigRelaySurvey');
  void reportSurvey(Uint8List data){
    final p=malloc<Uint8>(data.length);
    try{
      p.asTypedList(data.length).setAll(0,data);
      survey(p,data.length);
    }finally{malloc.free(p);}
  }
  late final frame = lib.lookupFunction<Void Function(Int32,Int32,Int32,Int32,Int32,Int32,Int32),
      void Function(int,int,int,int,int,int,int)>('PigTimedFrame');
  late final line = lib.lookupFunction<Int32 Function(Int32),int Function(int)>('PigLine');
  late final probe = lib.lookupFunction<Int32 Function(), int Function()>('PigProbe');
  late final status = lib.lookupFunction<Pointer<Utf8> Function(),
      Pointer<Utf8> Function()>('PigStatus');
  late final free = lib.lookupFunction<Void Function(Pointer<Utf8>),
      void Function(Pointer<Utf8>)>('PigFree');

  int send(String value, {bool init = false}) {
    final p = value.toNativeUtf8();
    try {
      return init ? start(p, Platform.isWindows ? 1 : 0) : select(p);
    } finally {
      malloc.free(p);
    }
  }

  Map<String, dynamic> read() {
    final p = status();
    try {
      return jsonDecode(p.toDartString()) as Map<String, dynamic>;
    } finally {
      free(p);
    }
  }
}

_Bridge? _bridge;
bool _starting = false;

const _vault = MethodChannel('pigdesk/pair');
bool _receive = true;
bool _resumed = false;
Future<Directory> _root() async {
  final base = await getApplicationSupportDirectory();
  return Directory('${base.path}/pigdesk-network').create(recursive:true);
}

bool _vaultFailed=false;
Future<void> _begin({bool interactive=false}) async {
  if (_bridge != null || _starting) return;
  _starting = true;
  try {
    final d = await _root();
    _receive = !await File('${d.path}/paused').exists();
    final b = _Bridge();
    if (b.send(d.path, init: true) == 0) throw StateError('start');
    _bridge = b;
    if (Platform.isWindows) {
      b.mode(0);
      _vaultFailed=false;
      try {
        final key=await _credential('read','desktop:host');
        final consent=File('${d.path}/account-access');
        if(key!=null && base64Decode(key).length!=48)throw StateError('vault');
        if(key==null && _receive){
          if(interactive)await consent.writeAsString('1',flush:true);
          _receive=await consent.exists();
        }
        b.setKey(key??'');
        b.mode(_receive?1:0);
      }catch(_){_receive=false;_vaultFailed=true;b.mode(0);}
    }
    try{await _credential('forget',_releaseKey);}catch(_){}
    await File('${d.path}/auto-login').writeAsString('1', flush:true);
  } finally { _starting = false; }
}

Future<void> showPigDesk(BuildContext context) =>
  showDialog<void>(context: context, builder: (_) => const _Devices());

class PigDeskButton extends StatelessWidget {
  const PigDeskButton({super.key});
  @override
  Widget build(BuildContext context) {
    if (!Platform.isAndroid && !Platform.isWindows) return const SizedBox.shrink();
    return TextButton.icon(
      icon: const Icon(Icons.devices, size: 20),
      label: Text(Platform.isWindows ? Msg.myDevices.text : Msg.devices.text),
      onPressed: () => showPigDesk(context),
    );
  }
}

Future<void> resumePigDesk(BuildContext context) async {
  if (_resumed || (!Platform.isWindows && !Platform.isAndroid)) return;
  _resumed = true;
  try {
    final d = await _root();
    if (!await File('${d.path}/auto-login').exists()) return;
    await _begin();
    if (!Platform.isAndroid) return;
    final pair = await _vault.invokeMethod<String>('resume', <String,dynamic>{});
    if (pair == null || pair.isEmpty || !context.mounted ||
        ModalRoute.of(context)?.isCurrent != true) return;
    await showDialog<void>(context: context, builder: (_) => _Devices(resume: pair));
  } catch (_) { /* The device panel offers manual login and retry. */ }
}

Future<String?> _credential(String method, String pair, {String secret = '', bool auto = false}) async {
  if (Platform.isAndroid) {
    final args = {'pair':pair, 'secret':secret, 'auto':auto};
    if (method == 'read') return _vault.invokeMethod<String>(method, args);
    await _vault.invokeMethod<bool>(method, args);
    return null;
  }
  final d = Directory('${(await _root()).path}/accounts-v1');
  if (method == 'forget' && pair.isEmpty) {
    if (await d.exists()) await d.delete(recursive: true);
    return null;
  }
  if (pair != _releaseKey && !RegExp(r'^[A-Za-z0-9_-]{1,128}:[A-Za-z0-9_-]{1,128}$').hasMatch(pair)) throw StateError('pair');
  final f = File('${d.path}/${base64Url.encode(utf8.encode(pair))}.bin');
  if (method == 'forget' || (method == 'save' && secret.isEmpty)) {
    if (await f.exists()) await f.delete();
    return null;
  }
  if (method == 'read' && !await f.exists()) return null;
  final value = method == 'save' ? secret : await f.readAsString();
  final bridge = _bridge ?? _Bridge();
  final k = pair.toNativeUtf8();
  final v = value.toNativeUtf8();
  try {
    final result = bridge.protect(k, v, method == 'save' ? 1 : 0);
    if (result == nullptr) throw StateError('vault');
    try {
      final out = result.toDartString();
      if (method == 'read') return out;
      await d.create(recursive:true);
      await f.writeAsString(out,flush:true);
    } finally { bridge.free(result); }
  } finally { malloc.free(k); malloc.free(v); }
  return null;
}

class PigDeskDirectory extends StatelessWidget {
  final bool onlineOnly;
  const PigDeskDirectory({super.key, required this.onlineOnly});
  @override
  Widget build(BuildContext context) => _Devices(tab: onlineOnly ? 2 : 1);
}

bool _pc(dynamic p) => (p['OS'] ?? '').toString().toLowerCase() == 'windows';
String _label(dynamic p) {
  final alias = (p['Alias'] ?? '').toString().trim();
  final name = (p['Name'] ?? '').toString().replaceFirst(RegExp('^pigdesk-',caseSensitive:false),'');
  return alias.isNotEmpty ? alias : name.isEmpty ? Msg.unnamed.text : name;
}

List<dynamic> _rows(List peers, int tab, String query, bool removed) {
  final key = query.trim().toLowerCase();
  final rows = peers.where((p) {
    if ((p['Removed']==true)!=removed) return false;
    if (tab>0 && !_pc(p)) return false;
    if (tab==2 && p['Online']!=true) return false;
    return '${_label(p)} ${p["Name"]} ${p["IP"]} ${p["ID"]}'.toLowerCase().contains(key);
  }).toList();
  rows.sort((a,b) {
    if (a['Online']!=b['Online']) return a['Online']==true ? -1 : 1;
    final order = _label(a).compareTo(_label(b));
    return order!=0 ? order : a['ID'].toString().compareTo(b['ID'].toString());
  });
  return rows;
}

class _Devices extends StatefulWidget {
  final String? resume;
  final int tab;
  const _Devices({this.resume, this.tab=0});
  @override
  State<_Devices> createState() => _DevicesState();
}

class _DevicesState extends State<_Devices> {
  Map<String, dynamic> info = {};
  Timer? timer;
  String? warning;
  bool showQR = false;
  String? pending;
  DateTime? deadline;
  bool probing = false;
  Future<void> scan() async {
    final code = await Navigator.of(context).push<String>(
      MaterialPageRoute(builder: (_) => const _Scan()));
    if (!mounted || code == null) return;
    final id = matchDevice(code, _rows(info['Peers'] ?? [],2,'',false));
    if (id == null) {
      setState(() => warning = code.isEmpty ? Msg.camera.text : Msg.invalidQR.text);
      return;
    }
    await pick(id);
  }

  String? resumePair;
  DateTime? resumeLimit;
  bool opening = false;
  String get pair => '${info["Self"]}:${info["Selected"]}';

  Future<bool> editLogin({bool first = false}) async {
    final target = pair;
    final password = TextEditingController();
    bool auto = false;
    if (Platform.isAndroid) {
      try { auto = await _vault.invokeMethod<String>('resume', <String,dynamic>{}) == target; } catch (_) {}
    }
    if (!mounted || pair != target) { password.dispose(); return false; }
    final name = _label((info['Peers'] as List).firstWhere((p) => p['ID'] == info['Selected']));
    final action = await showDialog<String>(context: context, builder: (ctx) =>
      StatefulBuilder(builder: (ctx, change) => AlertDialog(
        title: Text(first ? Msg.firstLogin.fmt(name) : Msg.editLogin.fmt(name)),
        content: SingleChildScrollView(child: Column(mainAxisSize: MainAxisSize.min, children: [
          Text(Msg.connectingTo.fmt(name)),
          Text(Msg.trusted.text),
          TextField(controller: password, obscureText: true, autocorrect: false, enableSuggestions: false,
            onChanged: (_) => change(() {}),
            decoration: InputDecoration(labelText: Msg.password.text)),
          if (Platform.isAndroid) CheckboxListTile(contentPadding: EdgeInsets.zero, value: auto,
            title: Text(Msg.autoConnect.text), onChanged: (v) => change(() => auto = v == true)),
        ])),
        actions: [
          if (!first) TextButton(onPressed: () => Navigator.pop(ctx,'forget'), child: Text(Msg.forget.text)),
          TextButton(onPressed: () => Navigator.pop(ctx), child: Text(Msg.cancel.text)),
          ElevatedButton(onPressed: password.text.isEmpty ? null : () => Navigator.pop(ctx,'save'),
            child: Text(first ? Msg.saveConnect.text : Msg.updatePassword.text)),
        ],
      )));
    try {
      if (!mounted || pair != target || action == null) return false;
      
      await _credential(action,target,secret:password.text,auto:auto);
      if (mounted) setState(() => warning = action == 'save' ? Msg.saved.text : Msg.forgot.text);
      return true;
    } catch (_) {
      if (mounted) setState(() => warning = Msg.vaultError.text);
      return false;
    } finally { password.clear(); }
  }

  Future<void> pick(String id) async {
    if (pending != null || opening) return;
    quick(id);
  }

  Future<void> logout() async {
    resumePair = null;
    pending = null;
    _bridge!.logout();
    try {
      final flag = File('${(await _root()).path}/auto-login');
      if (await flag.exists()) await flag.delete();
      await _credential('forget','');
    } catch (_) {
      if (mounted) setState(() => warning = Msg.clearError.text);
    }
  }

  Future<void> openDesktop(String local) async {
    if(opening)return;
    opening=true;
    final target=pair;
    try{
      String secret='';
      if(info['NeedsPassword']==true){
        secret=await _credential('read',target)??'';
        if(!mounted||pair!=target)return;
        if(secret.isEmpty){
          if(!await editLogin(first:true))return;
          secret=await _credential('read',target)??'';
          if(secret.isEmpty)return;
        }
      }
      if(!mounted || ModalRoute.of(context)?.isCurrent!=true)return;
      final now=_bridge?.read()??{};
      if(now['Local']!=local || now['Check']!='Ready' ||
         '${now["Self"]}:${now["Selected"]}'!=target)throw StateError('changed');
      final peer=(now['Peers'] as List).firstWhere((p)=>p['ID']==now['Selected']);
      await Navigator.push(context,MaterialPageRoute<void>(builder:(_)=>_Remote(local,secret,_label(peer),now['Ticket'] as String)));
    }catch(_){warning=Msg.changed.text;}
    finally{opening=false;if(mounted)refresh();}
  }

  Timer? probeTimer;
  void quick(String id) {
    choose(id);
    if (info['Selected'] != id) return;
    probing = false;
    pending = id;
    deadline = DateTime.now().add(const Duration(seconds: 12));
    probeTimer?.cancel();
    final elapsed=Stopwatch()..start();
    void poll(){
      if(!mounted||pending!=id)return;
      refresh();
      if(pending==id){
        probeTimer=Timer(Duration(milliseconds:elapsed.elapsedMilliseconds<1000?24:80),poll);
      }
    }
    poll();
  }


  @override
  void initState() {
    super.initState();
    refresh();
    resumePair = widget.resume;
    if (resumePair != null) {
      resumeLimit = DateTime.now().add(const Duration(seconds: 30));

    }
    timer = Timer.periodic(const Duration(seconds: 1), (_) => refresh());
  }

  @override
  void dispose() {

    probeTimer?.cancel();
    timer?.cancel();
    super.dispose();
  }

  bool launchPending=false;
  bool trustedLogin(Uri u)=>u.scheme=='https' && u.userInfo.isEmpty && u.port==443 &&
    ['login.tailscale.com','controlplane.tailscale.com'].contains(u.host);
  Future<void> browserLogin(Uri uri)async{
    try{if(trustedLogin(uri) && await launchUrl(uri,mode:LaunchMode.externalApplication))return;}catch(_){}
    if(mounted)setState(()=>warning=Msg.browserError.text);
  }

  void refresh() {
    if (!mounted) return;
    setState(() => info = _bridge?.read() ?? {});
    if(info['State']=='Running')launchPending=false;
    if(launchPending && ModalRoute.of(context)?.isCurrent==true){
      final uri=Uri.tryParse(info['AuthURL']??'');
      if(uri!=null && trustedLogin(uri)){launchPending=false;browserLogin(uri);}
    }
    if (resumePair != null && ModalRoute.of(context)?.isCurrent == true) {
      final id = resumePair!.split(':').last;
      if (DateTime.now().isAfter(resumeLimit!)) {
        resumePair = null;
        warning = Msg.timeout.text;
      } else if (info['State'] == 'Running' && '${info["Self"]}:$id' == resumePair &&
          (info['Peers'] as List? ?? []).any((p) => p['ID'] == id && p['Removed']!=true && p['Online'] == true)) {
        resumePair = null;
        quick(id);
        return;
      }
    }
    if (pending == null) return;
    if (info['Selected'] != pending || ModalRoute.of(context)?.isCurrent != true) {
      pending = null;
      return;
    }
    if (probing && info['Check']=='DesktopUnavailable') {
      pending = null;
      warning = Msg.handshakeError.text;
      return;
    }
    if (DateTime.now().isAfter(deadline!) || (probing && info['Check'] == 'Unavailable')) {
      pending=null;
      warning=Msg.noReply.text;
      return;
    }
    if ((info['Local'] ?? '').isEmpty) return;
    if (!probing) {
      probing = _bridge!.probe() == 1;
    } else if (info['Check'] == 'Ready') {
      pending = null;
      openDesktop(info['Local']);
    }
  }

  Future<void> start() async {
    if (_starting) return;
    if (_bridge!=null) {
      _bridge!.stop();
      _bridge=null;
    }
    try {
      launchPending=true;
      final result = _begin(interactive:true);
      setState(() => warning=null);
      await result;
    } catch (_) {
      warning=Msg.startError.text;
    }
    if (mounted) refresh();
  }

  void choose(String id) {
    resumePair = null;
    pending = null;
    warning = _bridge!.send(id) == 1 ? null : Msg.listChanged.text;
    refresh();
  }

  String query = '';
  bool removed = false;
  bool editing = false;

  Future<void> manage(dynamic p, String op) async {
    if (editing) return;
    final owner = info['Self'];
    final id = p['ID'] as String;
    final label = _label(p);
    final controller = TextEditingController(text:p['Alias'] ?? '');
    setState(() {editing = true; warning = null;});
    try {
      if (op=='password') {
        choose(id);
        if (info['Selected']==id) await editLogin();
        return;
      }
      final rename = op=='rename';
      final remove = op=='remove';
      final details = op=='info';
      final result = await showDialog<bool>(context:context,builder:(ctx)=>AlertDialog(
        title:Text(rename ? Msg.rename.text : remove ? Msg.confirmRemove.text : details ? Msg.details.text : Msg.confirmRestore.text),
        content: SingleChildScrollView(child: Column(mainAxisSize:MainAxisSize.min,crossAxisAlignment:CrossAxisAlignment.start,children:[
          Text(label,style:Theme.of(ctx).textTheme.titleMedium),
          Text('${p["Name"]} · ${p["IP"]}'),
          if (rename) TextField(controller:controller,autofocus:true,maxLength:64,
            decoration:InputDecoration(labelText:Msg.alias.text,hintText:Msg.aliasHint.text),
            onSubmitted:(_)=>Navigator.pop(ctx,true)),
          if (details) ...[
            SelectableText(Msg.deviceId.fmt(id)),
            Text('${p["OS"]} · ${p["Online"]==true ? Msg.online.text : Msg.offline.text}'),
            TextButton(onPressed:() async {
              await launchUrl(Uri.parse('https://login.tailscale.com/admin/machines'),mode:LaunchMode.externalApplication);
            },child:Text(Msg.tailscaleAdmin.text)),
          ] else if (remove)
            Text(Msg.removeHint.text)
          else if (!rename)
            Text(Msg.restoreHint.text),
        ])),
        actions:[
          TextButton(onPressed:()=>Navigator.pop(ctx,false),child:Text(details?Msg.close.text:Msg.cancel.text)),
          if (!details) FilledButton(onPressed:()=>Navigator.pop(ctx,true),child:Text(rename?Msg.save.text:remove?Msg.remove.text:Msg.restore.text)),
        ],
      ));
      if (result!=true || !mounted) return;
      final cmd = jsonEncode({'Owner':owner,'ID':id,'Op':op,'Alias':controller.text.trim()}).toNativeUtf8();
      try {
        if (_bridge?.edit(cmd)!=1) throw StateError('write');
      } finally {malloc.free(cmd);}
      if (remove) {
        if (resumePair=='$owner:$id') resumePair=null;

        try { await _credential('forget','$owner:$id'); }
        catch (_) {warning=Msg.eraseError.text;}
      }
      if (mounted) {
        refresh();
        if (warning==null) {
          ScaffoldMessenger.maybeOf(context)?.showSnackBar(SnackBar(duration:const Duration(seconds:2),
            content:Text(rename?Msg.renamed.text:remove?Msg.deleted.text:Msg.restored.text)));
        }
      }
    } catch (_) {
      if (mounted) setState(()=>warning=Msg.failed.text);
    } finally {
      if (mounted) setState(()=>editing=false);
    }
  }

  Widget row(dynamic p, bool busy) {
    final online=p['Online']==true;
    final desktop=_pc(p);
    final deleted=p['Removed']==true;
    final id=p['ID'] as String;
    final canConnect=desktop && online && !busy && !deleted;
    final color=online && !deleted ? const Color(0xff149b82) : Theme.of(context).disabledColor;
    return Card(key:ValueKey(id),margin:const EdgeInsets.symmetric(vertical:4),elevation:0,
      shape:RoundedRectangleBorder(borderRadius:BorderRadius.circular(12),side:BorderSide(color:Theme.of(context).dividerColor)),
      child:InkWell(onTap:canConnect?()=>pick(id):null,borderRadius:BorderRadius.circular(12),
        child:Padding(padding:const EdgeInsets.fromLTRB(10,10,2,10),child:Row(children:[
          Icon(desktop?Icons.desktop_windows_outlined:Icons.phone_android,color:color,size:22),
          const SizedBox(width:10),
          Expanded(child:Column(crossAxisAlignment:CrossAxisAlignment.start,children:[
            Text(_label(p),maxLines:2,overflow:TextOverflow.ellipsis,style:const TextStyle(fontWeight:FontWeight.w600)),
            Text('${deleted?Msg.removed.text:online?Msg.online.text:Msg.offline.text} · ${desktop?"Windows":p["OS"]}',style:Theme.of(context).textTheme.bodySmall),
            if (deleted || !desktop || (p['Alias']??'').isNotEmpty)
              Text(p['Alias']!=null && p['Alias']!=''?p['Name']:p['IP']??'',maxLines:1,overflow:TextOverflow.ellipsis,style:Theme.of(context).textTheme.bodySmall),
          ])),
          if (deleted) TextButton(onPressed:busy?null:()=>manage(p,'restore'),child:Text(Msg.restore.text))
          else if (desktop && online) TextButton(onPressed:canConnect?()=>pick(id):null,child:Text(pending==id?Msg.connecting.text:Msg.connect.text)),
          PopupMenuButton<String>(tooltip:Msg.manage.text,enabled:!busy,onSelected:(op)=>manage(p,op),
            itemBuilder:(_)=>[
              if (!deleted) PopupMenuItem(value:'rename',child:Text(Msg.rename.text)),
              if (!deleted && desktop) PopupMenuItem(value:'password',child:Text(Msg.credentials.text)),
              PopupMenuItem(value:'info',child:Text(Msg.details.text)),
              if (!deleted) PopupMenuItem(value:'remove',child:Text(Msg.deleteDevice.text,style:TextStyle(color:Colors.red))),
            ]),
        ]))));
  }
  @override void didChangeDependencies(){
    super.didChangeDependencies();
    Localizations.localeOf(context);
    warning=null;
  }
  @override
  Widget build(BuildContext context) {
    final auth = Uri.tryParse(info['AuthURL'] ?? '');
    final selected = info['Selected'] as String? ?? '';
    final route = {'Direct':Msg.direct.text, 'Relay':Msg.relay.text}[info['Route']] ?? Msg.pending.text;
    final peers = info['Peers'] as List? ?? [];
    final running = info['State']=='Running';
    final signedOut = info['Signout']=='done';
    final busy = pending!=null || opening || editing;
    final inline=widget.tab!=0;
    final visible = _rows(peers,widget.tab,query,removed);
    final computers = visible.where(_pc).toList();
    final others = visible.where((p)=>!_pc(p)).toList();
    final body=SingleChildScrollView(padding:inline?const EdgeInsets.symmetric(horizontal:12):EdgeInsets.zero,
      child:Column(mainAxisSize: MainAxisSize.min,crossAxisAlignment: CrossAxisAlignment.stretch,children:[
          if (inline) Text(widget.tab==2?Msg.accessible.text:Msg.addressBook.text,style:Theme.of(context).textTheme.titleMedium),
          if (info['Controlling']==true) Card(color:Colors.red.shade900,child:ListTile(
            title:Text(Msg.sharing.text,style:TextStyle(color:Colors.white)),
            trailing:FilledButton(onPressed:()async{
              _bridge?.mode(0);_receive=false;refresh();
              await File('${(await _root()).path}/paused').writeAsString('1');
            },child:Text(Msg.stop.text)))),
          if (Platform.isWindows && (info['Channel']??0)>0)
            TextButton.icon(icon:const Icon(Icons.forum),label:Text('${Msg.chatFiles.text} (${info["Pending"]})'),
              onPressed:(){final id=info['Channel'] as int;Navigator.push(context,MaterialPageRoute<void>(builder:(_)=>_Chat(channel:id)));}),
          if (Platform.isWindows && (info['LastDesktop'] ?? '') != '')
            Text(Msg.lastSession.fmt(sessionText(info['LastDesktop']))),
          if (warning!=null) Text(warning!,style:TextStyle(color:Theme.of(context).colorScheme.error)),
          if (_bridge == null || signedOut) ...[
            Text(Platform.isWindows?Msg.windowsIntro.text:Msg.intro.text),
            ElevatedButton(onPressed: _starting ? null : start,
              child: Text(_starting ? Msg.starting.text : Msg.login.text)),
          ] else if (info['Signout']=='pending') ...[
            Text(Msg.leaving.text),
          ] else ...[
            Text(running ? Msg.signedIn.fmt(info["Account"]) : Msg.status.fmt(statusText(info["State"]))),
            if (info['Signout']=='failed') Text(Msg.logoutError.text),
            if (info['State'] == 'Start failed' || info['State'] == 'Local API failed') ...[
              SelectableText(info['Detail']?.toString() ?? ''),
              ElevatedButton(onPressed: _starting ? null : start, child: Text(Msg.retry.text)),
            ],

            if (auth != null && trustedLogin(auth))
              ElevatedButton(onPressed:()=>browserLogin(auth),child:Text(Msg.browserLogin.text)),
            if (running && Platform.isWindows) ...[
              if(_vaultFailed)Text(Msg.vaultError.text),
              if(!inline)ListTile(contentPadding:EdgeInsets.zero,
                title:Text(info['Protected']==true?Msg.protected.text:Msg.needPassword.text),
                trailing:TextButton(onPressed:()=>_setPassword(context),child:Text(Msg.setPassword.text))),
              SwitchListTile(contentPadding: EdgeInsets.zero,title: Text(Msg.accept.text),
                subtitle: Text(!_receive ? Msg.paused.text : info['Inbound']=='ready' ? Msg.onlyTailscale.text : Msg.waiting.text),
                value: _receive, onChanged: _vaultFailed?null:(v) async {
                  final bridge=_bridge!;
                  if(!v){bridge.mode(0);setState(()=>_receive=false);}
                  try{
                    final d=await _root();
                    final f=File('${d.path}/paused');
                    if(!v){await f.writeAsString('1',flush:true);return;}
                    if(info['Protected']!=true)await File('${d.path}/account-access').writeAsString('1',flush:true);
                    if(await f.exists())await f.delete();
                    if(mounted && bridge==_bridge){bridge.mode(1);setState(()=>_receive=true);}
                  }catch(_){if(mounted)setState(()=>warning=Msg.saveError.text);}
                }),
              if(!inline)SwitchListTile(contentPadding:EdgeInsets.zero,title:Text(Msg.hostSound.text),
                subtitle:Text(Msg.audioScope.text),value:info['AllowSound']==true,
                onChanged:(v){_bridge?.allowSound(v?1:0);refresh();}),
              if(!inline)TextButton.icon(icon: const Icon(Icons.qr_code), label: Text(showQR ? Msg.hideCode.text : Msg.showCode.text),
                onPressed: () => setState(() => showQR = !showQR)),
              if (showQR) Center(child: QrImageView(data: 'pigdesk:v1:${info["Self"]}', size: 192, backgroundColor: Colors.white)),
            ],
            if (!inline && running && Platform.isAndroid)
              TextButton.icon(icon: const Icon(Icons.qr_code_scanner), label: Text(Msg.scan.text), onPressed: busy ? null : scan),
            if (resumePair!=null) TextButton(onPressed:()=>setState(()=>resumePair=null), child:Text(Msg.resuming.text)),
            if (running) ...[
              const SizedBox(height:8),
              TextField(onChanged:(v)=>setState(()=>query=v),
                decoration:InputDecoration(isDense:true,prefixIcon:Icon(Icons.search),hintText:Msg.search.text,border:OutlineInputBorder())),
              if (widget.tab!=2) Wrap(spacing:8,children:[
                ChoiceChip(selected:!removed,label:Text(Msg.devices.text),onSelected:(_)=>setState(()=>removed=false)),
                ChoiceChip(selected:removed,label:Text(Msg.removed.text),onSelected:(_)=>setState(()=>removed=true)),
              ]),
              if (visible.isEmpty) Padding(padding:const EdgeInsets.all(16),child:Text(query.isNotEmpty?Msg.noMatch.text:removed?Msg.noRemoved.text:widget.tab==2?Msg.noOnline.text:Msg.noDevices.text,textAlign:TextAlign.center)),
              for (final p in computers) row(p,busy),
              if (others.isNotEmpty) ExpansionTile(tilePadding:EdgeInsets.zero,
                initiallyExpanded:removed || query.isNotEmpty,
                title:Text(Msg.others.fmt(others.length)),children:[for (final p in others) row(p,busy)]),
              if (inline) Align(alignment:Alignment.centerLeft,child:TextButton.icon(
                icon:const Icon(Icons.settings_outlined),label:Text(Msg.all.text),onPressed:busy?null:()=>showPigDesk(context))),
            ],
            if (!inline && selected.isNotEmpty && !removed) ...[
              Text(Msg.route.fmt(route)),
              if (info['Check']=='Ready') Text(Msg.handshake.fmt(info["Millis"])),
              TextButton(onPressed: () => choose(''),child: Text(Msg.disconnect.text)),
            ],
            if (!inline && (running || info['Signout']=='failed')) TextButton(onPressed: busy ? null : logout,child:Text(Msg.logout.text)),
          ],
      ]));
    if (inline) return body;
    return AlertDialog(
      insetPadding: const EdgeInsets.symmetric(horizontal:16,vertical:24),
      title: Text(Msg.myDevices.text),
      content: SizedBox(width:470,child:body),
      actions: [TextButton(onPressed: () => Navigator.of(context).pop(), child: Text(Msg.close.text))],
    );
  }
}


const _releaseKey = 'pigdesk-release-v1';
Future<void> main()async{
  WidgetsFlutterBinding.ensureInitialized();
  await loadLanguage();
  await _loadPrefs();
  runApp(const PigApp());
}
class PigApp extends StatefulWidget{
  const PigApp({super.key});
  @override State<PigApp> createState()=>_PigAppState();
}
class _PigAppState extends State<PigApp> with WidgetsBindingObserver {
  @override void initState(){super.initState();WidgetsBinding.instance.addObserver(this);}
  @override void dispose(){WidgetsBinding.instance.removeObserver(this);super.dispose();}
  @override void didChangeLocales(List<Locale>? locales){
    if(selection.value=='system')setState(syncLanguage);
  }
  @override Widget build(BuildContext context)=>ValueListenableBuilder<String>(
    valueListenable:selection,builder:(_,id,child)=>MaterialApp(
    locale:currentLang.locale,
    supportedLocales:Language.values.map((l)=>l.locale),
    localizationsDelegates:GlobalMaterialLocalizations.delegates,
    debugShowCheckedModeBanner:false,title:'PigDesk',
    theme:ThemeData(colorSchemeSeed:const Color(0xff1369cf),useMaterial3:true),
    darkTheme:ThemeData(colorSchemeSeed:const Color(0xff479cff),brightness:Brightness.dark,useMaterial3:true),
    home:Home()));
}
class Home extends StatefulWidget{
  const Home({super.key});
  @override State<Home> createState()=>_HomeState();
}
class _HomeState extends State<Home>{
  bool online=true;
  @override void initState(){
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_)async{
      await resumePigDesk(context);
      if(mounted && ModalRoute.of(context)?.isCurrent==true)checkPigUpdate(context,silent:true);
    });
  }
  @override Widget build(BuildContext context){
    Localizations.localeOf(context);
    return Scaffold(
    appBar:AppBar(titleSpacing:12,title:Row(children:[
      Image.asset('branding/PigDesk.png',width:32,height:32,excludeFromSemantics:true),
      const SizedBox(width:8),
      const Flexible(child:FittedBox(fit:BoxFit.scaleDown,child:Text('PigDesk',style:TextStyle(fontWeight:FontWeight.w700))))]),
      actions:[if(MediaQuery.sizeOf(context).width<470)IconButton(tooltip:Msg.devices.text,icon:const Icon(Icons.devices),onPressed:()=>showPigDesk(context))else PigDeskButton(),IconButton(tooltip:Msg.preferences.text,onPressed:()=>_settings(context),icon:const Icon(Icons.settings_outlined)),LanguageMenu(),IconButton(tooltip:Msg.updates.fmt(pigVersion),onPressed:()=>checkPigUpdate(context),icon:const Icon(Icons.system_update_alt)),const SizedBox(width:8)]),
    body:SafeArea(child:Align(alignment:Alignment.topCenter,child:ConstrainedBox(
      constraints:const BoxConstraints(maxWidth:960),child:Column(children:[
        Padding(padding:const EdgeInsets.symmetric(vertical:12),child:SegmentedButton<bool>(
          segments:[ButtonSegment(value:true,label:Text(Msg.computers.text),icon:Icon(Icons.computer)),ButtonSegment(value:false,label:Text(Msg.addressBook.text),icon:Icon(Icons.contacts_outlined))],
          selected:{online},onSelectionChanged:(s)=>setState(()=>online=s.first))),
        Expanded(child:PigDeskDirectory(key:ValueKey(online),onlineOnly:online)),
        TextButton(onPressed:()=>checkPigUpdate(context),child:Text(Msg.footer.fmt(pigVersion))),
      ])))));
}
}
