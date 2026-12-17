import 'dart:convert';
import 'pigdesk.dart' show pigReleaseKey;
import 'dart:io';
import 'package:flutter/material.dart';
import 'package:url_launcher/url_launcher.dart';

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

Future<String> _read(HttpClient client, String token) async {
  final req = await client.getUrl(Uri.https('api.github.com', '/repos/$_repo/releases', {'per_page': '100'}));
  req.followRedirects = false;
  req.headers.set('Accept', 'application/vnd.github+json');
  req.headers.set(HttpHeaders.authorizationHeader, 'Bearer $token');
  final response = await req.close();
  if ([401,403,404].contains(response.statusCode)) {
    throw const HttpException('Access denied');
  }
  if (response.statusCode != 200) throw const HttpException('Release query failed');
  final data = jsonDecode(await utf8.decoder.bind(response).join()) as List;
  final latest = pigLatest(data, _asset);
  if (latest == null) return '暂未查到适用的已发布安装包。测试草稿请在发布页查看。';
  if (pigOrder(latest)! > pigOrder(pigVersion)!) return '发现新版 PigDesk $latest';
  return '当前已是最新版本（已发布的适用版本为 $latest）。';
}

Future<String> _query({String? save}) async {
  final client = HttpClient()..userAgent = 'PigDesk/$pigVersion';
  try {
    final key = save ?? await pigReleaseKey('read');
    if (key == null || key.isEmpty) {
      return '私有项目。可直接打开发布页查看，或在本机配置只读令牌以自动检查已发布版本。';
    }
    if (!RegExp(r'^github_pat_[A-Za-z0-9_]+$').hasMatch(key)) {
      return '只支持 GitHub 细粒度令牌。未更改配置。';
    }
    final message = await _read(client, key).timeout(const Duration(seconds: 10));
    if (save != null) {
      await pigReleaseKey('save', secret: key);
      return '已在本机加密保存。\n$message';
    }
    return message;
  } on HttpException {
    return '访问受限，请检查令牌有效期和仓库读取权限，或使用浏览器查看。';
  } catch (_) {
    return '检查失败，请检查网络或打开项目发布页。';
  } finally {
    client.close(force: true);
  }
}

bool _checked = false;
Future<void> checkPigUpdate(BuildContext context, {bool silent = false}) async {
  if (silent && _checked) return;
  _checked = true;
  var result = _query();
  if (silent) {
    final message = await result;
    if (!message.startsWith('发现新版') || !context.mounted) return;
  }
  if (!context.mounted) return;
  var failed = false;
  var busy = false;
  await showDialog<void>(context: context, builder: (ctx) => StatefulBuilder(
    builder: (ctx, change) => AlertDialog(
      title: const Text('PigDesk · 检查更新'),
      scrollable: true,
      content: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        const Text('当前版本 $pigVersion'),
        const SizedBox(height: 12),
        FutureBuilder<String>(future: result, builder: (_, s) =>
          s.connectionState == ConnectionState.done
            ? Text(s.data ?? '无法读取本机配置') : const LinearProgressIndicator()),
        TextButton(onPressed: busy ? null : () async {
          final value = await _askKey(ctx);
          if (value == null || !ctx.mounted) return;
          change(() {
            busy = true;
            result = value.isEmpty ? _clearKey() : _query(save: value);
          });
          await result;
          if (ctx.mounted) change(() => busy = false);
        }, child: const Text('私有更新设置')),
        const SizedBox(height: 12),
        Text('对应文件\n$_asset'),
        if (Platform.isAndroid) const Text('测试包使用临时签名，可能无法覆盖安装。'),
        if (failed) const SelectableText('浏览器打开失败，请复制链接\n$pigReleases'),
      ]),
      actions: [
        TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('关闭')),
        TextButton(onPressed: () async {
          try {
            if (await launchUrl(Uri.parse(pigReleases), mode: LaunchMode.externalApplication)) return;
          } catch (_) {}
          if (ctx.mounted) change(() => failed = true);
        }, child: const Text('打开 PigDesk 发布页')),
      ],
    )));
}


Future<String> _clearKey() async {
  try {
    await pigReleaseKey('forget');
    return '已移除本机更新令牌。';
  } catch (_) {
    return '无法清除，请检查本机密钥库。';
  }
}

Future<String?> _askKey(BuildContext context) async {
  String value = '';
  return showDialog<String>(context: context, builder: (c) => AlertDialog(
    scrollable: true,
    title: const Text('私有更新设置'),
    content: Column(mainAxisSize: MainAxisSize.min, children: [
      const Text('可选。只使用限定到 ShaXiaozhu/PigDesk 的 GitHub 细粒度令牌，Contents 设为只读。仅发送给 api.github.com，验证后加密保存在本机。无需提供 Tailscale 或桌面密码。'),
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
