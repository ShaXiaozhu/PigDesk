import 'dart:convert';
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

Future<String> _read(HttpClient client) async {
  final req = await client.getUrl(Uri.https('api.github.com', '/repos/$_repo/releases', {'per_page': '100'}));
  req.followRedirects = false;
  req.headers.set('Accept', 'application/vnd.github+json');
  final response = await req.close();
  if ([401,403,404].contains(response.statusCode)) {
    return '无法匿名读取私有版本或已受限。请在浏览器登录有仓库权限的 GitHub 账号，查看发布页。';
  }
  if (response.statusCode != 200) throw const HttpException('Release query failed');
  final data = jsonDecode(await utf8.decoder.bind(response).join()) as List;
  final latest = pigLatest(data, _asset);
  if (latest == null) return '暂未查到适用的已发布安装包。测试草稿请在发布页查看。';
  if (pigOrder(latest)! > pigOrder(pigVersion)!) return '发现新版 PigDesk $latest';
  return '当前已是最新版本（已发布的适用版本为 $latest）。';
}

Future<String> _query() async {
  final client = HttpClient()..userAgent = 'PigDesk/$pigVersion';
  try {
    return await _read(client).timeout(const Duration(seconds: 10));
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
  final result = _query();
  if (silent) {
    final message = await result;
    if (!message.startsWith('发现新版') || !context.mounted) return;
  }
  if (!context.mounted) return;
  var failed = false;
  await showDialog<void>(context: context, builder: (ctx) => StatefulBuilder(
    builder: (ctx, change) => AlertDialog(
      title: const Text('PigDesk · 检查更新'),
      scrollable: true,
      content: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        const Text('当前版本 $pigVersion'),
        const SizedBox(height: 12),
        FutureBuilder<String>(future: result, builder: (_, s) =>
          s.hasData ? Text(s.data!) : const LinearProgressIndicator()),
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
