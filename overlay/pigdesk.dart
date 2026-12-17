import 'dart:async';
import 'dart:convert';
import 'dart:ffi';
import 'dart:io';

import 'package:ffi/ffi.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart' show MethodChannel;
import 'package:path_provider/path_provider.dart';
import 'package:url_launcher/url_launcher.dart';

import 'package:qr_flutter/qr_flutter.dart';
import 'package:qr_code_scanner/qr_code_scanner.dart';

import 'common.dart' show connect;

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
  final key = GlobalKey(debugLabel: 'pigdesk-camera');
  QRViewController? controller;
  StreamSubscription<Barcode>? codes;
  bool done = false;

  @override
  void dispose() {
    codes?.cancel();
    controller?.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: const Text('扫描电脑上的 PigDesk 二维码')),
    body: QRView(key: key, onQRViewCreated: (c) {
      controller = c;
      codes = c.scannedDataStream.listen((scan) {
        if (!mounted || done || scan.code == null) return;
        done = true;
        Navigator.pop(context, scan.code);
      });
    }, onPermissionSet: (_, allowed) {
      if (!allowed && mounted && !done) {
        done = true;
        Navigator.pop(context, '');
      }
    }),
  );
}

class _Bridge {
  final DynamicLibrary lib;
  _Bridge() : lib = Platform.isWindows
      ? DynamicLibrary.open('${File(Platform.resolvedExecutable).parent.path}\\pigdesk.dll')
      : DynamicLibrary.open('libpigdesk.so');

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

class PigDeskButton extends StatelessWidget {
  const PigDeskButton({super.key});

  @override
  Widget build(BuildContext context) {
    if (!Platform.isAndroid && !Platform.isWindows) return const SizedBox.shrink();
    return IconButton(
      tooltip: 'PigDesk 私网连接',
      icon: const Icon(Icons.hub_outlined),
      onPressed: () => showDialog<void>(
        context: context, builder: (_) => const _Devices()),
    );
  }
}

const _vault = MethodChannel('pigdesk/pair');
bool _hostMode = Platform.isWindows;
bool _resumed = false;

Future<void> resumePigDesk(BuildContext context) async {
  if (!Platform.isAndroid || _resumed || _bridge != null) return;
  _resumed = true;
  try {
    final pair = await _vault.invokeMethod<String>('resume', <String,dynamic>{});
    if (pair == null || pair.isEmpty || !context.mounted ||
        ModalRoute.of(context)?.isCurrent != true || _bridge != null) return;
    await showDialog<void>(context: context, builder: (_) => _Devices(resume: pair));
  } catch (_) {
    // A missing key must never trigger an automatic connection.
  }
}

class _Devices extends StatefulWidget {
  final String? resume;
  const _Devices({this.resume});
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
  String? fallbackPeer;
  final fallback = TextEditingController();

  String? get backupId {
    final value = fallback.text.replaceAll(' ', '');
    return fallbackPeer == pending && RegExp(r'^[0-9]{6,16}$').hasMatch(value) ? value : null;
  }

  Future<void> scan() async {
    final code = await Navigator.of(context).push<String>(
      MaterialPageRoute(builder: (_) => const _Scan()));
    if (!mounted || code == null) return;
    final id = matchDevice(code, info['Peers'] ?? []);
    if (id == null) {
      setState(() => warning = code.isEmpty ? '未获得相机权限，请从列表选择电脑。' : '二维码无效，或设备不在当前私网中。');
      return;
    }
    choose(id);
  }

  String? resumePair;
  DateTime? resumeLimit;
  bool opening = false;
  String get pair => '${info["Self"]}:${info["Selected"]}';

  Future<void> editLogin() async {
    final target = pair;
    final password = TextEditingController();
    bool auto = false;
    try {
      auto = await _vault.invokeMethod<String>('resume', <String,dynamic>{}) == target;
    } catch (_) {}
    if (!mounted || pair != target) { password.dispose(); return; }
    final action = await showDialog<String>(context: context, builder: (ctx) =>
      StatefulBuilder(builder: (ctx, change) => AlertDialog(
        title: const Text('本机快捷登录'),
        content: SingleChildScrollView(child: Column(mainAxisSize: MainAxisSize.min, children: [
          const Text('仅在自己的手机上使用。保存会替换之前的快捷登录，留空则清除密码。手机解锁后可直接访问此电脑。'),
          TextField(controller: password, obscureText: true, autocorrect: false, enableSuggestions: false,
            decoration: const InputDecoration(labelText: '电脑的固定访问密码')),
          CheckboxListTile(contentPadding: EdgeInsets.zero, value: auto,
            title: const Text('打开应用时自动连接此电脑'), onChanged: (v) => change(() => auto = v == true)),
        ])),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx,'forget'), child: const Text('清除')),
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('取消')),
          ElevatedButton(onPressed: () => Navigator.pop(ctx,'save'), child: const Text('保存')),
        ],
      )));
    try {
      if (!mounted || pair != target || action == null) return;
      await _vault.invokeMethod<bool>(action, {'pair':target, 'secret':password.text, 'auto':auto});
      if (mounted) setState(() => warning = action == 'save' ? '快捷登录已保存' : '快捷登录已清除');
    } catch (_) {
      if (mounted) setState(() => warning = '本机密钥库操作失败，请手动验证。');
    } finally { password.clear(); }
  }

  Future<void> forget() async {
    resumePair = null;
    if (Platform.isAndroid) {
      try {
        await _vault.invokeMethod<bool>('forget', <String,dynamic>{});
      } catch (_) {
        if (mounted) setState(() => warning = '无法清除快捷登录，请在系统设置清除应用数据。');
        _bridge?.send('');
        return;
      }
    }
    if (mounted) choose('');
  }

  Future<void> openDesktop(String local, {bool relay = false}) async {
    if (opening) return;
    opening = true;
    final target = pair;
    String? secret;
    if (!relay && Platform.isAndroid) {
      try {
        secret = await _vault.invokeMethod<String>('read', {'pair':target});
      } catch (_) { secret = null; }
    }
    opening = false;
    if (!mounted || ModalRoute.of(context)?.isCurrent != true) return;
    final now = _bridge?.read() ?? {};
    if (!relay && (now['Local'] != local || now['Check'] != 'Ready' ||
        '${now["Self"]}:${now["Selected"]}' != target)) {
      setState(() => warning = '连接已变化，请重新选择设备。');
      return;
    }
    final home = Navigator.of(context).context;
    Navigator.of(context).pop();
    connect(home, local, forceRelay: relay, password: secret);
  }

  void quick(String id) {
    choose(id);
    if (info['Selected'] != id) return;
    probing = false;
    pending = id;
    if (fallbackPeer == id && backupId == null) {
      setState(() { warning = '请输入有效的 RustDesk 数字 ID。'; pending = null; });
      return;
    }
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
      WidgetsBinding.instance.addPostFrameCallback((_) { if (mounted) start(); });
    }
    timer = Timer.periodic(const Duration(seconds: 1), (_) => refresh());
  }

  @override
  void dispose() {
    fallback.dispose();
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
          (info['Peers'] as List? ?? []).any((p) => p['ID'] == id && p['Online'] == true)) {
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
    if (DateTime.now().isAfter(deadline!) || (probing && info['Check'] == 'Unavailable')) {
      final backup = backupId;
      pending = null;
      if (backup != null) {
        openDesktop(backup, relay: true);
      } else {
        warning = '未收到电脑确认。请核对电脑是否允许本机，或从首页使用原有 ID。';
      }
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
    setState(() { _starting = true; warning = null; });
    try {
      final dir = await getApplicationSupportDirectory();
      if (!mounted) return;
      if (_bridge != null) {
        _bridge!.stop();
        _bridge = null;
      }
      final b = _Bridge();
      if (b.send('${dir.path}/pigdesk-network', init: true) == 0) {
        throw StateError('start');
      }
      _bridge = b;
      if (Platform.isWindows) b.mode(_hostMode ? 1 : 0);
    } catch (_) {
      warning = '无法启动，请检查客户端是否包含对应架构的 PigDesk 动态库。';
    } finally {
      _starting = false;
      refresh();
    }
  }

  void choose(String id) {
    resumePair = null;
    pending = null;
    if (id != info['Selected']) {
      fallbackPeer = null;
      fallback.clear();
    }
    warning = _bridge!.send(id) == 1 ? null : '设备列表已变化，请重新选择。';
    refresh();
  }

  @override
  Widget build(BuildContext context) {
    final host = _hostMode;
    final auth = Uri.tryParse(info['AuthURL'] ?? '');
    final local = info['Local'] as String? ?? '';
    final selected = info['Selected'] as String? ?? '';
    final route = const {'Direct':'直连', 'Relay':'中继'}[info['Route']] ?? '待确认';
    return AlertDialog(
      title: Text(host ? 'PigDesk · 被控电脑' : 'PigDesk · 我的电脑'),
      content: SizedBox(width: 430, child: SingleChildScrollView(child: Column(
        mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (_bridge == null) ...[
            const Text('启用后，应用将加入你的 Tailscale 网络。请在两端登录同一个网络，并核对设备编号。'),
            ElevatedButton(onPressed: _starting ? null : start,
              child: Text(_starting ? '正在启动…' : '启用内置组网')),
          ] else ...[
            if (Platform.isWindows)
              Wrap(spacing: 8, children: [
                for (final role in [true,false])
                  ChoiceChip(label: Text(role ? '允许设备控制本机' : '控制另一台电脑'),
                    selected: role == host, onSelected: (_) {
                      if (host == role) return;
                      pending = null;
                      _bridge!.mode(role ? 1 : 0);
                      _hostMode = role;
                      warning = '已切换方向，原连接已断开。请重新选择设备。';
                      refresh();
                    }),
              ]),
            if (resumePair != null) TextButton(onPressed: () => setState(() => resumePair = null),
              child: const Text('正在恢复上次连接 · 取消')),
            Text('网络状态  ${info["State"]}'),
            if (info['State'] == 'Start failed' || info['State'] == 'Local API failed') ...[
              const Text('内置组网启动失败。请检查手机网络后重试。'),
              SelectableText(info['Detail']?.toString() ?? ''),
              ElevatedButton(onPressed: _starting ? null : start,
                child: Text(_starting ? '正在启动…' : '重新启动组网')),
            ],
            if ((info['Self'] ?? '').isNotEmpty)
              SelectableText('本机编号  ${info["Self"]}'),
            if (auth != null && auth.scheme == 'https' &&
                ['login.tailscale.com','controlplane.tailscale.com'].contains(auth.host))
              ElevatedButton(onPressed: () async {
                if (!await launchUrl(auth, mode: LaunchMode.externalApplication) && mounted) {
                  setState(() => warning = '无法打开授权页，请检查默认浏览器。');
                }
              }, child: const Text('在浏览器中授权此设备')),
            if (host) const Text('请在本定制版安全设置中启用直接 IP 访问，端口 21118。仅允许下方选中的设备，仍需通过桌面验证。'),
            if (host && (info['Self'] ?? '').isNotEmpty) ...[
              TextButton.icon(icon: const Icon(Icons.qr_code), label: Text(showQR ? '收起二维码' : '显示配对二维码'),
                onPressed: () => setState(() => showQR = !showQR)),
              if (showQR) Center(child: QrImageView(data: 'pigdesk:v1:${info["Self"]}', size: 192, backgroundColor: Colors.white)),
            ],
            if (Platform.isAndroid && info['State'] == 'Running')
              TextButton.icon(icon: const Icon(Icons.qr_code_scanner), label: const Text('扫码选择电脑'), onPressed: scan),
            if (info['Saved'] != null && (info['Saved'] as String).isNotEmpty)
              for (final p in info['Peers'] ?? [])
                if (p['ID'] == info['Saved'])
                  Card(child: Padding(padding: const EdgeInsets.all(12), child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start, children: [
                      Text('★ ${p["Name"]}', maxLines: 2, overflow: TextOverflow.ellipsis),
                      Text(p['ID'], style: Theme.of(context).textTheme.bodySmall),
                      TextButton(onPressed: pending != null ? null : () => host ? choose(p['ID']) : quick(p['ID']),
                        child: Text(host ? '允许此设备' : pending == null ? '一键连接' : '准备中…')),
                  ]))),
            if (selected.isEmpty && (info['Saved'] ?? '').isNotEmpty)
              TextButton(onPressed: forget, child: const Text('忘记设备并断开')),
            const Divider(),
            for (final p in info['Peers'] ?? [])
              ListTile(
                contentPadding: EdgeInsets.zero,
                title: Text(p['Name']),
                subtitle: Text('${p["ID"]} · ${p["Online"] ? "在线" : "离线"}'),
                trailing: selected == p['ID'] ? const Icon(Icons.check_circle) : null,
                onTap: () => choose(p['ID']),
              ),
            if (selected.isNotEmpty) ...[
              Text(local.isEmpty ? '正在准备连接…' : '私网通道已就绪 · $route'),
              if (!host) ...[
                if (Platform.isAndroid)
                  TextButton.icon(onPressed: pending == null ? editLogin : null,
                    icon: const Icon(Icons.lock_outline), label: const Text('保存密码与自动连接')),
                if (info['Check'] == 'Ready') Text('上次私网握手 ${info["Millis"]} ms'),
                CheckboxListTile(contentPadding: EdgeInsets.zero, title: const Text('私网握手失败时使用原有 RustDesk 中继'),
                  subtitle: const Text('仅本次面板有效，仍需通过桌面验证'),
                  value: fallbackPeer == selected, onChanged: pending != null ? null : (v) => setState(() {
                    fallback.clear();
                    fallbackPeer = v == true ? selected : null;
                  })),
                if (fallbackPeer == selected)
                  TextField(controller: fallback, enabled: pending == null, keyboardType: TextInputType.number,
                    decoration: const InputDecoration(labelText: '该电脑的 RustDesk 数字 ID')),
                ElevatedButton(onPressed: pending != null ? null : () => quick(selected),
                  child: Text(pending != null ? '正在检查连接…' : '连接桌面')),
              ],
              TextButton(onPressed: forget, child: const Text('断开并忘记设备')),
            ],
          ],
          if (warning != null) Text(warning!,style: TextStyle(color: Theme.of(context).colorScheme.error)),
        ],
      ))),
      actions: [TextButton(onPressed: () => Navigator.of(context).pop(),
        child: const Text('关闭窗口'))],
    );
  }
}
