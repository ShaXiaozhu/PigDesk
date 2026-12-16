import 'dart:async';
import 'dart:convert';
import 'dart:ffi';
import 'dart:io';

import 'package:ffi/ffi.dart';
import 'package:flutter/material.dart';
import 'package:path_provider/path_provider.dart';
import 'package:url_launcher/url_launcher.dart';

import 'common.dart' show connect;

class _Bridge {
  final DynamicLibrary lib;
  _Bridge() : lib = Platform.isWindows
      ? DynamicLibrary.open('${File(Platform.resolvedExecutable).parent.path}\\pigdesk.dll')
      : DynamicLibrary.open('libpigdesk.so');

  late final start = lib.lookupFunction<Int32 Function(Pointer<Utf8>, Int32),
      int Function(Pointer<Utf8>, int)>('PigStart');
  late final select = lib.lookupFunction<Int32 Function(Pointer<Utf8>),
      int Function(Pointer<Utf8>)>('PigSelect');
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

class _Devices extends StatefulWidget {
  const _Devices();
  @override
  State<_Devices> createState() => _DevicesState();
}

class _DevicesState extends State<_Devices> {
  Map<String, dynamic> info = {};
  Timer? timer;
  String? warning;

  @override
  void initState() {
    super.initState();
    refresh();
    timer = Timer.periodic(const Duration(seconds: 1), (_) => refresh());
  }

  @override
  void dispose() {
    timer?.cancel();
    super.dispose();
  }

  void refresh() {
    if (mounted) setState(() => info = _bridge?.read() ?? {});
  }

  Future<void> start() async {
    if (_starting) return;
    setState(() { _starting = true; warning = null; });
    try {
      final dir = await getApplicationSupportDirectory();
      if (!mounted) return;
      final b = _Bridge();
      if (b.send('${dir.path}/pigdesk-network', init: true) == 0) {
        throw StateError('start');
      }
      _bridge = b;
    } catch (_) {
      warning = '无法启动，请检查客户端是否包含对应架构的 PigDesk 动态库。';
    } finally {
      _starting = false;
      refresh();
    }
  }

  void choose(String id) {
    warning = _bridge!.send(id) == 1 ? null : '设备列表已变化，请重新选择。';
    refresh();
  }

  @override
  Widget build(BuildContext context) {
    final host = Platform.isWindows;
    final auth = Uri.tryParse(info['AuthURL'] ?? '');
    final local = info['Local'] as String? ?? '';
    final selected = info['Selected'] as String? ?? '';
    final route = const {'Direct':'直连', 'Relay':'中继'}[info['Route']] ?? '待确认';
    return AlertDialog(
      title: Text(host ? 'PigDesk · 允许手机连接' : 'PigDesk · 我的电脑'),
      content: SizedBox(width: 430, child: SingleChildScrollView(child: Column(
        mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (_bridge == null) ...[
            const Text('启用后，应用将加入你的 Tailscale 网络。请在两端登录同一个网络，并核对设备编号。'),
            ElevatedButton(onPressed: _starting ? null : start,
              child: Text(_starting ? '正在启动…' : '启用内置组网')),
          ] else ...[
            Text('网络状态  ${info["State"]}'),
            SelectableText('本机编号  ${info["Self"]}'),
            if (auth != null && auth.scheme == 'https' &&
                ['login.tailscale.com','controlplane.tailscale.com'].contains(auth.host))
              ElevatedButton(onPressed: () async {
                if (!await launchUrl(auth, mode: LaunchMode.externalApplication) && mounted) {
                  setState(() => warning = '无法打开授权页，请检查默认浏览器。');
                }
              }, child: const Text('在浏览器中授权此设备')),
            if (host) const Text('请在本定制版安全设置中启用直接 IP 访问，端口 21118。仅允许下方选中的设备，仍需通过桌面验证。'),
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
              if (!host && local.isNotEmpty)
                ElevatedButton(onPressed: () {
                  final home = Navigator.of(context).context;
                  Navigator.of(context).pop();
                  connect(home, local);
                }, child: const Text('连接桌面')),
              TextButton(onPressed: () => choose(''), child: const Text('断开并取消选择')),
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
