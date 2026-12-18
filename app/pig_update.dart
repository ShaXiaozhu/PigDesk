import 'language.dart';
import 'dart:convert';

import 'dart:io';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:path_provider/path_provider.dart';
import 'package:crypto/crypto.dart';

const pigVersion = '@VERSION@';
const _repo = 'ShaXiaozhu/PigDesk';
const pigReleases = 'https://github.com/$_repo/releases';
final _asset = Platform.isAndroid ? 'PigDesk.apk' : 'PigDesk-windows-x64.zip';

int? pigOrder(String version) {
  final m = RegExp(r'^0\.1\.(\d{1,5})(?:\+(\d{1,2}))?$').firstMatch(version);
  return m == null ? null : int.parse(m[1]!) * 100 + int.parse(m[2] ?? '1');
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

Future<_Result> _read(HttpClient client) async {
  final req = await client.getUrl(Uri.https('api.github.com', '/repos/$_repo/releases', {'per_page':'100'}));
  req.followRedirects = false;
  req.headers.set('Accept', 'application/vnd.github+json');
  final response = await req.close();
  if (response.statusCode != 200) throw const HttpException('Access denied');
  final data = jsonDecode(await utf8.decoder.bind(response).join()) as List;
  final latest = pigLatest(data, _asset);
  if (latest == null || pigOrder(latest)! < 2001) return _Result(Msg.noRelease.text);
  if (pigOrder(latest)! <= pigOrder(pigVersion)!) return _Result(Msg.upToDate.text);
  final row = data.firstWhere((e) => e['tag_name'] == 'pigdesk-v$latest' && e['draft'] == false);
  final a = (row['assets'] as List).singleWhere((e) => e['name'] == _asset);
  final digest = a['digest'].toString();
  final sig = RegExp(r'^PigDesk-Windows-Ed25519: ([A-Za-z0-9+/=]+)', multiLine:true)
      .firstMatch(row['body'].toString())?.group(1) ?? '';
  if (!RegExp(r'^sha256:[0-9a-f]{64}$').hasMatch(digest) || a['size'] > 250000000 ||
      (Platform.isWindows && sig.isEmpty)) return _Result(Msg.unsigned.text);
  return _Result(Msg.available.fmt(latest, (a['size']/1048576).toStringAsFixed(1)),
      _Release(latest,digest.substring(7),sig,a['id'],a['size']));
}

Future<_Result> _query() async {
  final client = HttpClient()..userAgent = 'PigDesk/$pigVersion';
  try {
    final result = await _read(client).timeout(const Duration(seconds:20));
    return result;
  } on HttpException {
    return _Result(Msg.rateLimit.text);
  } catch (_) {
    return _Result(Msg.checkError.text);
  } finally { client.close(force:true); }
}

bool pigAssetHost(Uri uri) => uri.scheme == 'https' && uri.port == 443 &&
    uri.userInfo.isEmpty && const {'release-assets.githubusercontent.com',
    'objects.githubusercontent.com','github-releases.githubusercontent.com'}.contains(uri.host);

Future<void> _download(HttpClient client, _Release v, File file, void Function(double) progress) async {
  final req = await client.getUrl(Uri.https('api.github.com','/repos/$_repo/releases/assets/${v.id}'));
  req.followRedirects = false;
  req.headers.set('Accept','application/octet-stream');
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
        void refresh() => change(() {
          result = _query();
          status = '';
          cached = null;
        });
        Future<void> install(_Release release) async {
          change(() { busy = true; status = Msg.preparing.text; });
          final client = HttpClient()..userAgent = 'PigDesk/$pigVersion'..connectionTimeout = const Duration(seconds:20);
          try {
            final dir = Directory('${(await getTemporaryDirectory()).path}/pig-updates');
            await dir.create(recursive:true);
            final file = cached ?? File('${dir.path}/${release.version}-$_asset');
            if (cached == null) {
              await _download(client,release,file,(p) {
                if (ctx.mounted) change(() {progress=p;status=Msg.downloading.fmt((p*100).floor());});
              }).timeout(const Duration(minutes:15));
              cached = file;
            }
            if (!ctx.mounted) return;
            change(() {progress=null; status=Msg.validating.text;});
            if (Platform.isAndroid) {
              final ok = await const MethodChannel('pigdesk/pair').invokeMethod<bool>('install',{'path':file.path});
              status = ok == true ? Msg.confirm.text : Msg.permission.text;
            } else if (Platform.isWindows) {
              final root = File(Platform.resolvedExecutable).parent.path;
              final temp = await dir.createTemp('apply-');
              final helper = await File('$root/pigupdate.exe').copy('${temp.path}/pigupdate.exe');
              final args = [root,file.path,release.version,release.signature,pid.toString(),currentLang.name];
              final test = await Process.run(helper.path,['check',...args],workingDirectory:temp.path);
              if (test.exitCode != 0) throw StateError('verify');
              if (!ctx.mounted) return;
              await Process.start(helper.path,['apply',...args],mode:ProcessStartMode.detached,workingDirectory:temp.path);
              exit(0);
            }
          } catch (_) {
            status = cached == null ? Msg.downloadError.text : Msg.installError.text;
            cached = null;
          } finally {
            client.close(force:true);
            if (ctx.mounted) change(() {busy=false;progress=null;});
          }
        }
        return PopScope(canPop:!busy,child:AlertDialog(
          title: Text(Msg.checkTitle.text), scrollable:true,
          content: Column(crossAxisAlignment:CrossAxisAlignment.start,children:[
            Text(Msg.current.fmt(pigVersion)), const SizedBox(height:12),
            if (!waiting) Text(s.data?.message ?? Msg.checkFailed.text),
            if (v!=null) Text(Platform.isWindows ? Msg.restartHint.text : Msg.installHint.text),
            if (status.isNotEmpty) Text(status),
            if (waiting || busy) LinearProgressIndicator(value:progress),
          ]),
          actions:[
            TextButton(onPressed:busy ? null : () => Navigator.pop(ctx),child:Text(Msg.close.text)),
            if (!waiting && v == null) TextButton(onPressed:()=>refresh(),child:Text(Msg.again.text)),
            if (v!=null) ElevatedButton(onPressed:busy ? null : ()=>install(v),
              child:Text(cached != null ? Msg.resume.text : Platform.isWindows ? Msg.restart.text : Msg.download.text)),
          ]));
      })));
  } finally { _showing = false; }
}

