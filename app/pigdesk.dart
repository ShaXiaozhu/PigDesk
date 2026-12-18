import 'dart:async';
import 'dart:convert';
import 'dart:ffi';
import 'dart:io';

import 'package:ffi/ffi.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart' show MethodChannel, KeyEvent, KeyUpEvent, LogicalKeyboardKey, HardwareKeyboard;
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
    appBar:AppBar(title:const Text('扫描电脑上的 PigDesk 二维码')),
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

Future<void> _begin() async {
  if (_bridge != null || _starting) return;
  _starting = true;
  try {
    final d = await _root();
    _receive = !await File('${d.path}/paused').exists();
    final b = _Bridge();
    if (b.send(d.path, init: true) == 0) throw StateError('start');
    _bridge = b;
    if (Platform.isWindows) {
      b.mode(_receive ? 1 : 0);
      try{b.setKey(await _credential('read','desktop:host') ?? '');}catch(_){b.setKey('');}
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
      label: Text(Platform.isWindows ? 'Tailscale · 我的设备' : '设备'),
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
  return alias.isNotEmpty ? alias : name.isEmpty ? '未命名设备' : name;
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
      setState(() => warning = code.isEmpty ? '未获得相机权限，请从列表选择电脑。' : '二维码无效，或设备不在当前私网中。');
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
        title: Text(first ? '首次连接 · $name' : '管理密码 · $name'),
        content: SingleChildScrollView(child: Column(mainAxisSize: MainAxisSize.min, children: [
          Text('正在连接 $name'),
          const Text('固定密码仅加密保存在本机。请在可信设备上使用。'),
          TextField(controller: password, obscureText: true, autocorrect: false, enableSuggestions: false,
            onChanged: (_) => change(() {}),
            decoration: const InputDecoration(labelText: '这台电脑的固定访问密码')),
          if (Platform.isAndroid) CheckboxListTile(contentPadding: EdgeInsets.zero, value: auto,
            title: const Text('打开应用时自动连接此电脑'), onChanged: (v) => change(() => auto = v == true)),
        ])),
        actions: [
          if (!first) TextButton(onPressed: () => Navigator.pop(ctx,'forget'), child: const Text('清除密码')),
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('取消')),
          ElevatedButton(onPressed: password.text.isEmpty ? null : () => Navigator.pop(ctx,'save'),
            child: Text(first ? '保存并连接' : '更新密码')),
        ],
      )));
    try {
      if (!mounted || pair != target || action == null) return false;
      
      await _credential(action,target,secret:password.text,auto:auto);
      if (mounted) setState(() => warning = action == 'save' ? '已保存。如提示密码错误，请在设备旁修改。' : '已清除该电脑密码');
      return true;
    } catch (_) {
      if (mounted) setState(() => warning = '本机密钥库操作失败，可清除后重试。');
      return false;
    } finally { password.clear(); }
  }

  Future<void> pick(String id) async {
    if (pending != null || opening) return;
    choose(id);
    if (info['Selected'] != id) return;
    final target = pair;
    bool stored = false;
    try { stored = (await _credential('read',target))?.isNotEmpty == true; } catch (_) {}
    if (!mounted || pair != target) return;
    if (!stored && !await editLogin(first:true)) return;
    if (mounted && pair == target) quick(id);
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
      if (mounted) setState(() => warning = '本机数据清除失败，请检查应用存储。');
    }
  }

  Future<void> openDesktop(String local) async {
    if(opening)return;
    opening=true;
    final target=pair;
    try{
      final secret=await _credential('read',target);
      if(!mounted || ModalRoute.of(context)?.isCurrent!=true)return;
      final now=_bridge?.read()??{};
      if(secret==null || secret.isEmpty || now['Local']!=local || now['Check']!='Ready' ||
         '${now["Self"]}:${now["Selected"]}'!=target)throw StateError('changed');
      final peer=(now['Peers'] as List).firstWhere((p)=>p['ID']==now['Selected']);
      await Navigator.push(context,MaterialPageRoute<void>(builder:(_)=>_Remote(local,secret,_label(peer))));
    }catch(_){warning='无法读取密码或连接已变化，请重新选择设备。';}
    finally{opening=false;if(mounted)refresh();}
  }

  void quick(String id) {
    choose(id);
    if (info['Selected'] != id) return;
    probing = false;
    pending = id;
    deadline = DateTime.now().add(const Duration(seconds: 12));
    refresh();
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

    timer?.cancel();
    super.dispose();
  }

  void refresh() {
    if (!mounted) return;
    setState(() => info = _bridge?.read() ?? {});
    if (resumePair != null && ModalRoute.of(context)?.isCurrent == true) {
      final id = resumePair!.split(':').last;
      if (DateTime.now().isAfter(resumeLimit!)) {
        resumePair = null;
        warning = '等待电脑上线超时，请手动选择。';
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
      warning = '私网已连接，但未收到电脑的桌面握手。请检查被控端是否启用接收、是否已从设备列表移除此设备，以及双方版本是否匹配。';
      return;
    }
    if (DateTime.now().isAfter(deadline!) || (probing && info['Check'] == 'Unavailable')) {
      pending=null;
      warning='未收到回应，请确认对方已登录同一账号、设置密码并开启接收。';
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
      final result = _begin();
      setState(() => warning=null);
      await result;
    } catch (_) {
      warning='启动失败，请检查应用文件及存储权限。';
    }
    if (mounted) refresh();
  }

  void choose(String id) {
    resumePair = null;
    pending = null;
    warning = _bridge!.send(id) == 1 ? null : '设备列表已变化，请重新选择。';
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
        title:Text(rename ? '编辑备注' : remove ? '从本机删除设备？' : details ? '设备详情' : '恢复设备？'),
        content: SingleChildScrollView(child: Column(mainAxisSize:MainAxisSize.min,crossAxisAlignment:CrossAxisAlignment.start,children:[
          Text(label,style:Theme.of(ctx).textTheme.titleMedium),
          Text('${p["Name"]} · ${p["IP"]}'),
          if (rename) TextField(controller:controller,autofocus:true,maxLength:64,
            decoration:const InputDecoration(labelText:'备注名',hintText:'例如：书房电脑，留空恢复原名'),
            onSubmitted:(_)=>Navigator.pop(ctx,true)),
          if (details) ...[
            SelectableText('设备编号  $id'),
            Text('${p["OS"]} · ${p["Online"]==true ? "在线" : "离线"}'),
            TextButton(onPressed:() async {
              await launchUrl(Uri.parse('https://login.tailscale.com/admin/machines'),mode:LaunchMode.externalApplication);
            },child:const Text('在 Tailscale 管理设备')),
          ] else if (remove)
            const Text('将断开该设备、清除本机保存的密码和自动连接，并阻止它通过本机 PigDesk 私网通道连接。可在“已删除”中恢复。其他客户端和 Tailscale 账号中的设备不受影响。')
          else if (!rename)
            const Text('重新显示该设备并恢复同账号私网访问。已删除的密码不会恢复。'),
        ])),
        actions:[
          TextButton(onPressed:()=>Navigator.pop(ctx,false),child:Text(details?'关闭':'取消')),
          if (!details) FilledButton(onPressed:()=>Navigator.pop(ctx,true),child:Text(rename?'保存':remove?'删除':'恢复')),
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
        catch (_) {warning='设备已移除，但清除密码失败。请在退出登录时清除全部快捷密码。';}
      }
      if (mounted) {
        refresh();
        if (warning==null) {
          ScaffoldMessenger.maybeOf(context)?.showSnackBar(SnackBar(duration:const Duration(seconds:2),
            content:Text(rename?'备注已保存':remove?'已从本机删除':'设备已恢复')));
        }
      }
    } catch (_) {
      if (mounted) setState(()=>warning='未能完成操作，请检查设备状态和本机存储后重试。');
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
            Text('${deleted?"已删除":online?"在线":"离线"} · ${desktop?"Windows":p["OS"]}',style:Theme.of(context).textTheme.bodySmall),
            if (deleted || !desktop || (p['Alias']??'').isNotEmpty)
              Text(p['Alias']!=null && p['Alias']!=''?p['Name']:p['IP']??'',maxLines:1,overflow:TextOverflow.ellipsis,style:Theme.of(context).textTheme.bodySmall),
          ])),
          if (deleted) TextButton(onPressed:busy?null:()=>manage(p,'restore'),child:const Text('恢复'))
          else if (desktop && online) TextButton(onPressed:canConnect?()=>pick(id):null,child:Text(pending==id?'连接中':'连接')),
          PopupMenuButton<String>(tooltip:'管理设备',enabled:!busy,onSelected:(op)=>manage(p,op),
            itemBuilder:(_)=>[
              if (!deleted) const PopupMenuItem(value:'rename',child:Text('编辑备注')),
              if (!deleted && desktop) const PopupMenuItem(value:'password',child:Text('管理密码')),
              const PopupMenuItem(value:'info',child:Text('设备详情')),
              if (!deleted) const PopupMenuItem(value:'remove',child:Text('删除设备',style:TextStyle(color:Colors.red))),
            ]),
        ]))));
  }
  @override
  Widget build(BuildContext context) {
    final auth = Uri.tryParse(info['AuthURL'] ?? '');
    final selected = info['Selected'] as String? ?? '';
    final route = const {'Direct':'直连', 'Relay':'中继'}[info['Route']] ?? '待确认';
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
          if (inline) Text(widget.tab==2?'可访问的设备':'地址簿',style:Theme.of(context).textTheme.titleMedium),
          if (info['Controlling']==true) Card(color:Colors.red.shade900,child:ListTile(
            title:const Text('正在共享本机桌面',style:TextStyle(color:Colors.white)),
            trailing:FilledButton(onPressed:()async{
              _bridge?.mode(0);_receive=false;refresh();
              await File('${(await _root()).path}/paused').writeAsString('1');
            },child:const Text('立即停止')))),
          if (Platform.isWindows && (info['LastDesktop'] ?? '') != '')
            Text('最近接收记录 · ${info["LastDesktop"]}'),
          if (warning!=null) Text(warning!,style:TextStyle(color:Theme.of(context).colorScheme.error)),
          if (_bridge == null || signedOut) ...[
            const Text('登录后将自动恢复组网。同一账号的设备无需逐台批准，桌面仍验证固定密码。'),
            ElevatedButton(onPressed: _starting ? null : start,
              child: Text(_starting ? '正在启动…' : '使用 Tailscale 登录')),
          ] else if (info['Signout']=='pending') ...[
            const Text('正在退出…'),
          ] else ...[
            Text(running ? '已登录 · ${info["Account"]}' : '状态 · ${info["State"] ?? "启动中"}'),
            if (info['Signout']=='failed') const Text('退出失败，已暂停接收，请重试退出。'),
            if (info['State'] == 'Start failed' || info['State'] == 'Local API failed') ...[
              SelectableText(info['Detail']?.toString() ?? ''),
              ElevatedButton(onPressed: _starting ? null : start, child: const Text('重试')),
            ],

            if (auth != null && auth.scheme == 'https' &&
                ['login.tailscale.com','controlplane.tailscale.com'].contains(auth.host))
              ElevatedButton(onPressed: () async {
                if (!await launchUrl(auth, mode: LaunchMode.externalApplication) && mounted) {
                  setState(() => warning = '无法打开授权页，请检查默认浏览器。');
                }
              }, child: const Text('在浏览器中登录 Tailscale')),
            if (!inline && running && Platform.isWindows) ...[
              ListTile(contentPadding:EdgeInsets.zero,
                title:Text(info['Protected']==true?'本机访问密码已设置':'请先设置本机访问密码'),
                trailing:TextButton(onPressed:()=>_setPassword(context),child:const Text('设置密码'))),
              SwitchListTile(contentPadding: EdgeInsets.zero,title: const Text('接收同账号设备连接'),
                subtitle: Text(!_receive ? '已暂停' : info['Protected']!=true?'未设置密码，禁止接收':info['Inbound']=='ready' ? '仅通过 Tailscale 接收' : '正在准备接收连接'),
                value: _receive, onChanged: (v) async {
                  _bridge!.mode(v ? 1 : 0);
                  setState(() => _receive=v);
                  final f=File('${(await _root()).path}/paused');
                  if (!v) { await f.writeAsString('1'); } else if (await f.exists()) { await f.delete(); }
                }),
              TextButton.icon(icon: const Icon(Icons.qr_code), label: Text(showQR ? '收起二维码' : '显示配对二维码'),
                onPressed: () => setState(() => showQR = !showQR)),
              if (showQR) Center(child: QrImageView(data: 'pigdesk:v1:${info["Self"]}', size: 192, backgroundColor: Colors.white)),
            ],
            if (!inline && running && Platform.isAndroid)
              TextButton.icon(icon: const Icon(Icons.qr_code_scanner), label: const Text('扫码连接'), onPressed: busy ? null : scan),
            if (resumePair!=null) TextButton(onPressed:()=>setState(()=>resumePair=null), child:const Text('正在恢复连接 · 取消')),
            if (running) ...[
              const SizedBox(height:8),
              TextField(onChanged:(v)=>setState(()=>query=v),
                decoration:const InputDecoration(isDense:true,prefixIcon:Icon(Icons.search),hintText:'搜索备注、名称或 IP',border:OutlineInputBorder())),
              if (widget.tab!=2) Wrap(spacing:8,children:[
                ChoiceChip(selected:!removed,label:const Text('设备'),onSelected:(_)=>setState(()=>removed=false)),
                ChoiceChip(selected:removed,label:const Text('已删除'),onSelected:(_)=>setState(()=>removed=true)),
              ]),
              if (visible.isEmpty) Padding(padding:const EdgeInsets.all(16),child:Text(query.isNotEmpty?'没有匹配的设备':removed?'暂无已删除设备':widget.tab==2?'暂无在线电脑，请确认对方已登录 Tailscale。':'暂无设备',textAlign:TextAlign.center)),
              for (final p in computers) row(p,busy),
              if (others.isNotEmpty) ExpansionTile(tilePadding:EdgeInsets.zero,
                initiallyExpanded:removed || query.isNotEmpty,
                title:Text('其他设备（${others.length}）'),children:[for (final p in others) row(p,busy)]),
              if (inline) Align(alignment:Alignment.centerLeft,child:TextButton.icon(
                icon:const Icon(Icons.settings_outlined),label:const Text('管理全部设备'),onPressed:busy?null:()=>showPigDesk(context))),
            ],
            if (!inline && selected.isNotEmpty && !removed) ...[
              Text('路径 · $route'),
              if (info['Check']=='Ready') Text('桌面握手 ${info["Millis"]} ms'),
              TextButton(onPressed: () => choose(''),child: const Text('断开当前连接')),
            ],
            if (!inline && (running || info['Signout']=='failed')) TextButton(onPressed: busy ? null : logout,child:const Text('退出登录并清除本机快捷密码')),
          ],
      ]));
    if (inline) return body;
    return AlertDialog(
      insetPadding: const EdgeInsets.symmetric(horizontal:16,vertical:24),
      title: const Text('Tailscale · 我的设备'),
      content: SizedBox(width:470,child:body),
      actions: [TextButton(onPressed: () => Navigator.of(context).pop(), child: const Text('关闭'))],
    );
  }
}


const _releaseKey = 'pigdesk-release-v1';
void main(){
  WidgetsFlutterBinding.ensureInitialized();
  runApp(MaterialApp(debugShowCheckedModeBanner:false,title:'PigDesk',
    theme:ThemeData(colorSchemeSeed:const Color(0xff1369cf),useMaterial3:true),
    darkTheme:ThemeData(colorSchemeSeed:const Color(0xff479cff),brightness:Brightness.dark,useMaterial3:true),
    home:const Home()));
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
  @override Widget build(BuildContext context)=>Scaffold(
    appBar:AppBar(title:const Text('PigDesk',style:TextStyle(fontWeight:FontWeight.w700)),
      actions:[const PigDeskButton(),IconButton(tooltip:'检查更新 · $pigVersion',onPressed:()=>checkPigUpdate(context),icon:const Icon(Icons.system_update_alt)),const SizedBox(width:8)]),
    body:SafeArea(child:Align(alignment:Alignment.topCenter,child:ConstrainedBox(
      constraints:const BoxConstraints(maxWidth:960),child:Column(children:[
        Padding(padding:const EdgeInsets.symmetric(vertical:12),child:SegmentedButton<bool>(
          segments:const [ButtonSegment(value:true,label:Text('在线电脑'),icon:Icon(Icons.computer)),ButtonSegment(value:false,label:Text('地址簿'),icon:Icon(Icons.contacts_outlined))],
          selected:{online},onSelectionChanged:(s)=>setState(()=>online=s.first))),
        Expanded(child:PigDeskDirectory(key:ValueKey(online),onlineOnly:online)),
        TextButton(onPressed:()=>checkPigUpdate(context),child:const Text('PigDesk $pigVersion  ·  检查更新')),
      ])))));
}
