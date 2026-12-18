import 'dart:convert';
import 'pigdesk.dart' show pigReleaseKey;
import 'dart:io';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:path_provider/path_provider.dart';
import 'package:crypto/crypto.dart';

const pigVersion = '@VERSION@';
const _repo = 'ShaXiaozhu/PigDesk';
const pigReleases = 'https://github.com/$_repo/releases';
final _asset = Platform.isAndroid ? 'PigDesk-Directory.apk' : 'PigDesk-windows-x64.zip';

int? pigOrder(String version) {
  final m = RegExp(r'^0\.1\.(\d{1,5})\+(\d{1,2})$').firstMatch(version);
  return m == null ? null : int.parse(m[1]!) * 100 + int.parse(m[2]!);
}

String? pigLatest(List<dynamic> releases, String asset) {
  String? best;
  for (final row in releases) {
    if (row is! Map || row['draft'] != false || row['assets'] is! List) continue;
    final tag = row['tag_name'].toString();
    if (!tag.startsWith('pigdesk-v')) continue;
    final v = tag.substring('pigdesk-v'.length);
    final order = pigOrder(v);
    if (order == null || order <= (pigOrder(best ?? '') ?? -1)) continue;
    if ((row['assets'] as List).any((a) => a is Map && a['name'] == asset &&
        a['state'] == 'uploaded' && (a['size'] ?? 0) > 0)) best = v;
  }
  return best;
}

class _Release {
  final String version, digest, signature;
  final int id, size;
  _Release(this.version, this.digest, this.signature, this.id, this.size);
}
class _Result {
  final String message;
  final _Release? release;
  _Result(this.message, [this.release]);
}

Future<_Result> _read(HttpClient client, String token) async {
  final req = await client.getUrl(Uri.https('api.github.com', '/repos/$_repo/releases', {'per_page':'100'}));
  req.followRedirects = false;
  req.headers.set('Accept', 'application/vnd.github+json');
  req.headers.set(HttpHeaders.authorizationHeader, 'Bearer $token');
  final response = await req.close();
  if (response.statusCode != 200) throw const HttpException('Access denied');
  final data = jsonDecode(await utf8.decoder.bind(response).join()) as List;
  final latest = pigLatest(data, _asset);
  if (latest == null) return _Result('暂时没有适用的版本。');
  if (pigOrder(latest)! <= pigOrder(pigVersion)!) return _Result('当前已是最新版本。');
  final row = data.firstWhere((e) => e['tag_name'] == 'pigdesk-v$latest' && e['draft'] == false);
  final a = (row['assets'] as List).singleWhere((e) => e['name'] == _asset);
  final digest = a['digest'].toString();
  final sig = RegExp(r'^PigDesk-Windows-Ed25519: ([A-Za-z0-9+/=]+)', multiLine:true)
      .firstMatch(row['body'].toString())?.group(1) ?? '';
  if (!RegExp(r'^sha256:[0-9a-f]{64}$').hasMatch(digest) || a['size'] > 250000000 ||
      (Platform.isWindows && sig.isEmpty)) return _Result('版本缺少校验信息，已停止更新。');
  return _Result('发现新版 $latest · ${(a['size']/1048576).toStringAsFixed(1)} MB',
      _Release(latest,digest.substring(7),sig,a['id'],a['size']));
}

Future<_Result> _query({String? save}) async {
  final client = HttpClient()..userAgent = 'PigDesk/$pigVersion';
  try {
    if (save == '') {
      await pigReleaseKey('forget');
      return _Result('已移除更新令牌。');
    }
    final key = save ?? await pigReleaseKey('read');
    if (key == null || key.isEmpty) return _Result('首次更新请在下方配置 PigDesk 仓库只读令牌。');
    if (!RegExp(r'^github_pat_[A-Za-z0-9_]+$').hasMatch(key)) return _Result('请使用 GitHub 细粒度令牌。');
    final result = await _read(client,key).timeout(const Duration(seconds:20));
    if (save != null) await pigReleaseKey('save',secret:key);
    return result;
  } on HttpException {
    return _Result('请检查令牌有效期、仓库读取权限和访问频率。');
  } catch (_) {
    return _Result('检查失败，请检查网络和本机密钥库。');
  } finally { client.close(force:true); }
}

bool pigAssetHost(Uri uri) => uri.scheme == 'https' && uri.port == 443 &&
    uri.userInfo.isEmpty && const {'release-assets.githubusercontent.com',
    'objects.githubusercontent.com','github-releases.githubusercontent.com'}.contains(uri.host);

Future<void> _download(HttpClient client, _Release v, File file, void Function(double) progress) async {
  final req = await client.getUrl(Uri.https('api.github.com','/repos/$_repo/releases/assets/${v.id}'));
  req.followRedirects = false;
  req.headers.set('Accept','application/octet-stream');
  req.headers.set(HttpHeaders.authorizationHeader,'Bearer ${await pigReleaseKey("read")}');
  var response = await req.close();
  if (response.statusCode == 302) {
    final uri = Uri.parse(response.headers.value(HttpHeaders.locationHeader)!);
    if (!pigAssetHost(uri)) throw StateError('redirect');
    await response.drain<void>();
    final next = await client.getUrl(uri);
    next.followRedirects = false;
    response = await next.close();
  }
  if (response.statusCode != 200) throw StateError('http');
  var received = 0;
  var percent = -1;
  final sink = file.openWrite();
  try {
    await sink.addStream(response.timeout(const Duration(seconds:45)).map((chunk) {
      received += chunk.length;
      if (received > v.size) throw StateError('size');
      if (received*100~/v.size != percent) {
        percent = received*100~/v.size;
        progress(received/v.size);
      }
      return chunk;
    }));
  } finally { await sink.close(); }
  if (received != v.size || (await sha256.bind(file.openRead()).first).toString() != v.digest) {
    throw StateError('checksum');
  }
}

bool _checked = false, _showing = false;
Future<void> checkPigUpdate(BuildContext context, {bool silent = false}) async {
  if (_showing || (silent && _checked)) return;
  _checked = true;
  var result = _query();
  if (silent && (await result).release == null) return;
  if (!context.mounted || _showing) return;
  _showing = true;
  var busy = false;
  String status = '';
  double? progress;
  File? cached;
  try {
    await showDialog<void>(context: context, barrierDismissible:false, builder:(ctx) => StatefulBuilder(
      builder:(ctx,change) => FutureBuilder<_Result>(future:result, builder:(_,s) {
        final waiting = s.connectionState != ConnectionState.done;
        final v = waiting ? null : s.data?.release;
        void refresh([String? key]) => change(() {
          result = _query(save:key);
          status = '';
          cached = null;
        });
        Future<void> install(_Release release) async {
          change(() { busy = true; status = '正在准备更新…'; });
          final client = HttpClient()..userAgent = 'PigDesk/$pigVersion'..connectionTimeout = const Duration(seconds:20);
          try {
            final dir = Directory('${(await getTemporaryDirectory()).path}/pig-updates');
            await dir.create(recursive:true);
            final file = cached ?? File('${dir.path}/${release.version}-$_asset');
            if (cached == null) {
              await _download(client,release,file,(p) {
                if (ctx.mounted) change(() {progress=p;status='正在下载 ${(p*100).floor()}%';});
              }).timeout(const Duration(minutes:15));
              cached = file;
            }
            if (!ctx.mounted) return;
            change(() {progress=null; status='正在验证安装包…';});
            if (Platform.isAndroid) {
              final ok = await const MethodChannel('pigdesk/pair').invokeMethod<bool>('install',{'path':file.path});
              status = ok == true ? '请在系统窗口确认安装。' : '请允许安装此来源的应用，返回后点「继续安装」。';
            } else if (Platform.isWindows) {
              final root = File(Platform.resolvedExecutable).parent.path;
              final temp = await dir.createTemp('apply-');
              final helper = await File('$root/pigupdate.exe').copy('${temp.path}/pigupdate.exe');
              final args = [root,file.path,release.version,release.signature,pid.toString()];
              final test = await Process.run(helper.path,['check',...args],workingDirectory:temp.path);
              if (test.exitCode != 0) throw StateError('verify');
              if (!ctx.mounted) return;
              await Process.start(helper.path,['apply',...args],mode:ProcessStartMode.detached,workingDirectory:temp.path);
              exit(0);
            }
          } catch (_) {
            status = cached == null ? '下载或校验失败，请检查网络和令牌后重试。' : '安装失败，请检查签名、磁盘空间和安装权限。';
            cached = null;
          } finally {
            client.close(force:true);
            if (ctx.mounted) change(() {busy=false;progress=null;});
          }
        }
        return PopScope(canPop:!busy,child:AlertDialog(
          title: const Text('PigDesk · 检查更新'), scrollable:true,
          content: Column(crossAxisAlignment:CrossAxisAlignment.start,children:[
            const Text('当前版本 $pigVersion'), const SizedBox(height:12),
            if (!waiting) Text(s.data?.message ?? '检查失败'),
            if (v!=null) Text(Platform.isWindows ? '请先结束远控会话。更新后将重启 PigDesk。' : '下载完成后需确认系统安装提示。'),
            if (status.isNotEmpty) Text(status),
            if (waiting || busy) LinearProgressIndicator(value:progress),
            TextButton(onPressed:busy || waiting ? null : () async {
              final key = await _askKey(ctx);
              if (key != null && ctx.mounted) refresh(key);
            },child:const Text('私有更新设置')),
          ]),
          actions:[
            TextButton(onPressed:busy ? null : () => Navigator.pop(ctx),child:const Text('关闭')),
            if (!waiting && v == null) TextButton(onPressed:()=>refresh(),child:const Text('重新检查')),
            if (v!=null) ElevatedButton(onPressed:busy ? null : ()=>install(v),
              child:Text(cached != null ? '继续安装' : Platform.isWindows ? '更新并重启' : '下载并安装')),
          ]));
      })));
  } finally { _showing = false; }
}

Future<String?> _askKey(BuildContext context) async {
  String value = '';
  return showDialog<String>(context: context, builder: (c) => AlertDialog(
    scrollable: true,
    title: const Text('私有更新设置'),
    content: Column(mainAxisSize: MainAxisSize.min, children: [
      const Text('只使用限定到 ShaXiaozhu/PigDesk 的 GitHub 细粒度令牌，Contents 设为只读。仅发送给 api.github.com，验证后加密保存在本机。无需提供 Tailscale 或桌面密码。'),
      TextField(obscureText: true, enableSuggestions: false, autocorrect: false,
        onChanged: (v) => value = v.trim(),
        decoration: const InputDecoration(labelText: '只读令牌')),
    ]),
    actions: [
      TextButton(onPressed: () => Navigator.pop(c), child: const Text('取消')),
      TextButton(onPressed: () => Navigator.pop(c, ''), child: const Text('清除本机令牌')),
      TextButton(onPressed: () {
        if (value.isNotEmpty) Navigator.pop(c, value);
      }, child: const Text('验证并保存')),
    ],
  ));
}
