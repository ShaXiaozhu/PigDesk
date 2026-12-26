import 'dart:typed_data';
import 'dart:async';
import 'package:url_launcher/url_launcher.dart';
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
  final bool failed;
  _Result(this.message, [this.release,this.failed=false]);
}

List<Map<String,dynamic>> pigFeed(String page,String asset){
  final items=<Map<String,dynamic>>[];
  final pattern=RegExp(r'PigDesk-Asset-v1 (0\.1\.\d{1,5}) (PigDesk\.apk|PigDesk-windows-x64\.zip) (\d{1,9}) ([0-9a-f]{64}) (-|[a-zA-Z0-9+/]{86}==)(?=<|\s|$)');
  for(final m in pattern.allMatches(page)){
    final size=int.parse(m[3]!);
    if(m[2]!=asset||size<1||size>250000000||asset.endsWith('.zip')&&m[5]=='-')continue;
    items.add({'draft':false,'tag_name':'pigdesk-v'+m[1]!,
      'body':'PigDesk-Windows-Ed25519: '+m[5]!,
      'assets':[{'name':asset,'id':0,'size':size,'state':'uploaded','digest':'sha256:'+m[4]!}]});
  }
  return items;
}
class _QueryError implements Exception{
  final String message;
  _QueryError(this.message);
}
Future<_Result> _read(HttpClient client,bool web) async {
  final req = await client.getUrl(web?Uri.parse(pigReleases):Uri.https('api.github.com', '/repos/$_repo/releases', {'per_page':'10'}));
  req.followRedirects = false;
  req.headers.set('Accept', web?'text/html':'application/vnd.github+json');
  final response = await req.close();
  final code=response.statusCode;
  if(code==429||code==403&&response.headers.value('x-ratelimit-remaining')=='0')throw _QueryError(Msg.rateLimit.text);
  if(code!=200)throw _QueryError('GitHub HTTP $code');
  int length=0;
  final raw=await utf8.decoder.bind(response.map((chunk){
    length+=chunk.length;
    if(length>4194304)throw const FormatException('size');
    return chunk;
  })).join();
  return _parseFeed(raw,web);
}
_Result _parseFeed(String raw,bool web){
  final data=web?pigFeed(raw,_asset):jsonDecode(raw);
  if(data is! List||web&&data.isEmpty)throw const FormatException('feed');
  final latest = pigLatest(data, _asset);
  if (latest == null || pigOrder(latest)! < 2001) throw _QueryError(Msg.noRelease.text);
  if (pigOrder(latest)! <= pigOrder(pigVersion)!) return _Result(Msg.upToDate.text);
  final row = data.firstWhere((e) => e['tag_name'] == 'pigdesk-v$latest' && e['draft'] == false);
  final a = (row['assets'] as List).singleWhere((e) => e['name'] == _asset);
  final digest = a['digest'].toString();
  final sig = RegExp(r'^PigDesk-Windows-Ed25519: ([A-Za-z0-9+/=]+)', multiLine:true)
      .firstMatch(row['body'].toString())?.group(1) ?? '';
  if (!RegExp(r'^sha256:[0-9a-f]{64}$').hasMatch(digest) || a['size'] > 250000000 ||
      (Platform.isWindows && sig.isEmpty)) throw _QueryError(Msg.unsigned.text);
  return _Result(Msg.available.fmt(latest, (a['size']/1048576).toStringAsFixed(1)),
      _Release(latest,digest.substring(7),sig,a['id'],a['size']));
}

bool pigAssetHost(Uri uri) => uri.scheme == 'https' && uri.port == 443 &&
    uri.userInfo.isEmpty && const {'release-assets.githubusercontent.com',
    'objects.githubusercontent.com','github-releases.githubusercontent.com'}.contains(uri.host);


// Optional encrypted DNS is restricted to public update hosts. TLS still verifies the original name.
bool updateHostAllowed(String h)=>const {'github.com','api.github.com','release-assets.githubusercontent.com','objects.githubusercontent.com','github-releases.githubusercontent.com'}.contains(h);
List<InternetAddress> updateAddresses(dynamic raw){
  if(raw is! Map||raw['Status']!=0||raw['Answer'] is! List)return [];
  final addresses=<InternetAddress>[];
  for(final a in raw['Answer']){
    if(a is! Map||a['type']!=1||a['data'] is! String)continue;
    final ip=InternetAddress.tryParse(a['data']);
    if(ip==null||ip.type!=InternetAddressType.IPv4)continue;
    final b=ip.rawAddress,x=b[0],y=b[1];
    if(x==0||x==10||x==127||x>=224||x==169&&y==254||x==192&&y==168||
       x==172&&y>=16&&y<=31||x==100&&y>=64&&y<=127||x==198&&(y==18||y==19))continue;
    addresses.add(ip);
  }
  return addresses;
}
Future<InternetAddress> _lookupUpdate(String host)async{
  try{
    return await _resolveVia(host,'1.1.1.1').timeout(const Duration(milliseconds:2500));
  }catch(_){
    return _resolveVia(host,'1.0.0.1').timeout(const Duration(milliseconds:3000));
  }
}
Future<InternetAddress> _resolveVia(String host,String server)async{
  if(!updateHostAllowed(host))throw StateError('host');
  final dns=HttpClient()..connectionTimeout=const Duration(seconds:4);
  try{
    dns.connectionFactory=(uri,proxy,port)=>Socket.startConnect(proxy??InternetAddress(server),port??443);
    final request=await dns.getUrl(Uri.https('cloudflare-dns.com','/dns-query',{'name':host,'type':'A'}));
    request.followRedirects=false;
    request.headers.set('Accept','application/dns-json');
    final res=await request.close();
    if(res.statusCode!=200)throw const HttpException('resolver');
    int size=0;
    final data=await utf8.decoder.bind(res.map((b){
      size+=b.length;if(size>65536)throw const FormatException();return b;
    })).join();
    final candidates=updateAddresses(jsonDecode(data));
    if(candidates.isEmpty)throw const SocketException('DNS');
    return candidates.first;
  }finally{dns.close(force:true);}
}
Future<HttpClient> _client(bool encrypted)async{
  final client=HttpClient()..userAgent='PigDesk/$pigVersion'..connectionTimeout=const Duration(seconds:15);
  if(Platform.isAndroid&&!encrypted){
    try{
      final proxy=await const MethodChannel('pigdesk/update').invokeMethod<String>('proxy').timeout(const Duration(seconds:2));
      if(proxy!=null&&proxy.startsWith('PROXY '))client.findProxy=(_)=>proxy;
    }catch(_){}
  }
  if(encrypted){
    // Explicit DNS retry must not send the unresolved name back to a failing proxy.
    client.findProxy=(_)=>'DIRECT';
    client.connectionFactory=(uri,proxy,port)async{
      if(proxy!=null)return Socket.startConnect(proxy,port!);
      if(uri.scheme!='https'||uri.port!=443||!updateHostAllowed(uri.host))throw StateError('update host');
      final ip=await _lookupUpdate(uri.host).timeout(const Duration(seconds:6));
      return Socket.startConnect(ip,443);
    };
  }
  return client;
}

String _failure(Object e){
  if(e is _QueryError)return e.message;
  if(e is PlatformException){
    if(e.code=='HTTP')return 'HTTP '+(e.message??'?');
    if(e.code=='UnknownHostException')return 'DNS';
    if(e.code=='SocketTimeoutException')return Msg.updateTimeout.text;
    if(e.code.startsWith('SSL'))return Msg.updateTls.text;
    return e.code;
  }
  if(e is TimeoutException)return Msg.updateTimeout.text;
  if(e is HandshakeException)return Msg.updateTls.text;
  if(e is SocketException){
    if(e.message.contains('host lookup')||e.message=='DNS')return 'DNS';
    return 'TCP '+(e.osError?.errorCode.toString()??Msg.updateTransport.text);
  }
  if(e is HttpException)return Msg.updateTransport.text;
  return Msg.updateData.text;
}
Future<_Result>? _activeCheck;
Future<_Result> _query({bool encrypted=false}){
  if(encrypted)return _checkSources(true);
  return _activeCheck??=_checkSources(false).whenComplete((){_activeCheck=null;});
}

Future<_Result> _checkSources(bool encrypted)async{
  final result=Completer<_Result>();
  _Result? current;
  final reasons=<String>[];
  final clients=<HttpClient>{};
  Future<void> attempt(bool web,bool native)async{
    final host=web?'github.com':'api.github.com';
    HttpClient? client;
    try{
      final _Result value;
      if(native){
        final bytes=await const MethodChannel('pigdesk/update').invokeMethod<Uint8List>('releases',web).timeout(const Duration(seconds:8));
        if(result.isCompleted)return;
        if(bytes==null)throw const FormatException('empty');
        value=_parseFeed(utf8.decode(bytes),web);
      }else{
        client=await _client(encrypted);
        if(result.isCompleted)return;
        clients.add(client);
        value=await _read(client,web).timeout(Duration(seconds:encrypted?20:15));
      }
      // A cached up-to-date page must not suppress a newer API response.
      if(value.release==null){
        current=value;
      }else if(!result.isCompleted){
        result.complete(value);
      }
    }catch(e){
      final reason='$host · '+_failure(e);
      if(!reasons.contains(reason))reasons.add(reason);
    }finally{
      clients.remove(client);
      client?.close(force:true);
    }
  }
  Future<void> run()async{
    // Use different stacks concurrently. Only try the opposite pairing after failure.
    final android=Platform.isAndroid&&!encrypted;
    await Future.wait([attempt(false,android),attempt(true,false)]);
    if(!result.isCompleted&&current==null){
      await Future<void>.delayed(const Duration(milliseconds:600));
      await Future.wait([attempt(false,false),attempt(true,android)]);
    }
    if(!result.isCompleted)result.complete(current??_Result(reasons.join('\n'),null,true));
  }
  unawaited(run());
  final answer=await result.future;
  for(final c in clients){c.close(force:true);}
  return answer;
}

// Each route owns its socket. Race actual package bytes and keep the
// winning connection open, including when the web feed has no API ID.
class UpdateSource {
  final Future<(int,Stream<List<int>>)> Function(int) open;
  final void Function() close;
  UpdateSource(Future<Stream<List<int>>> Function() full,this.close)
      : open=((_) async => (0,await full()));
  UpdateSource.ranged(this.open,this.close);
}

// A partial body is usable only if it covers the exact remaining bytes.
// A server that ignores Range can still supply a complete fresh download.
int? updateResponseStart(int status,int offset,int size,int length,String? range){
  if(size<=0||offset<0||offset>=size)return null;
  if(status==200&&range==null&&(length==-1||length==size))return 0;
  if(status==206&&offset>0&&range=='bytes $offset-${size-1}/$size'&&
      (length==-1||length==size-offset))return offset;
  return null;
}

class _RangeRejected implements Exception {}

Future<(int,Stream<List<int>>)> _openAsset(HttpClient client,_Release v,bool api,int offset) async {
  final uri=api
      ? Uri.https('api.github.com','/repos/$_repo/releases/assets/${v.id}')
      : Uri.parse('$pigReleases/download/pigdesk-v${v.version}/$_asset');
  Future<HttpClientResponse> request(Uri url) async {
    final req=await client.getUrl(url);
    req.followRedirects=false;
    req.headers.set('Accept','application/octet-stream');
    req.headers.set('Accept-Encoding','identity');
    if(offset>0)req.headers.set('Range','bytes=$offset-');
    return req.close();
  }
  var response=await request(uri);
  if(response.statusCode==302){
    final target=Uri.parse(response.headers.value(HttpHeaders.locationHeader)!);
    if(!pigAssetHost(target))throw StateError('redirect');
    await response.drain<void>();
    response=await request(target);
  }
  final start=updateResponseStart(response.statusCode,offset,v.size,response.contentLength,
      response.headers.value('Content-Range'));
  if(start==null){
    if(offset>0)throw _RangeRejected();
    throw const HttpException('invalid package response');
  }
  return (start,response);
}

UpdateSource _source(_Release release,bool encrypted,{bool api=false,InternetAddressType? family}){
  HttpClient? active;
  bool closed=false;
  Future<(int,Stream<List<int>>)> fetch(int offset)async{
    final client=await _client(encrypted);
    if(closed){client.close(force:true);throw StateError('cancelled');}
    active=client;
    if(family!=null){
      client.connectionFactory=(uri,proxy,port)async{
        if(proxy!=null)throw const HttpException('use configured proxy');
        if(uri.scheme!='https'||uri.port!=443||!updateHostAllowed(uri.host))throw StateError('update host');
        final addresses=await InternetAddress.lookup(uri.host,type:family);
        if(closed||addresses.isEmpty)throw const SocketException('unavailable');
        return Socket.startConnect(addresses.first,443);
      };
    }
    if(api&&release.id==0){
      // A fast HTML response has no numeric asset ID. Only reuse an
      // API result if it describes the exact package the user accepted.
      final found=(await _read(client,false)).release;
      if(found==null||found.id<=0||found.version!=release.version||
          found.digest!=release.digest||found.size!=release.size||(Platform.isWindows&&found.signature!=release.signature)){
        throw const HttpException('different asset');
      }
      return _openAsset(client,found,true,offset);
    }
    return _openAsset(client,release,api,offset);
  }
  return UpdateSource.ranged((offset)async{
    try{
      return await fetch(offset);
    }on _RangeRejected{
      active?.close(force:true);
      return fetch(0);
    }
  },(){
    closed=true;
    active?.close(force:true);
  });
}

List<UpdateSource Function()> _routes(_Release release,bool encrypted)=>[
                ()=>_source(release,encrypted),
                ()=>_source(release,encrypted,api:true),
                if(!encrypted)()=>_source(release,false,family:InternetAddressType.IPv4),
                if(!encrypted)()=>_source(release,false,family:InternetAddressType.IPv6),
              ];

Future<void> downloadFastestUpdate(List<UpdateSource Function()> routes,File file,
    int size,String digest,void Function(double) progress) async {
  // Race the official URL and API only. Family overrides are independent
  // recovery attempts, so they never crowd out a slow system connection.
  final remaining=routes.take(2).toList();
  final recovery=[...routes.skip(2),...routes.take(2)];
  // Trust only bytes written during this invocation for this release.
  // A prior file on disk is never a checkpoint.
  int saved=0;
  bool resumeEnabled=true;
  Object? failure;
  final deadline=Stopwatch()..start();
  const limit=Duration(minutes:15);
  while((remaining.isNotEmpty||recovery.isNotEmpty)&&deadline.elapsed<limit){
    if(remaining.isEmpty){
      progress(0);
      remaining.add(recovery.removeAt(0));
    }
    final racing=remaining.length>1;
    final checkpoint=saved;
    final sources=remaining.map((factory)=>factory()).toList();
    final winner=Completer<int>();
    final finished=Completer<void>();
    var pending=sources.length;
    Future<void> attempt(int index)async{
      final source=sources[index];
      StreamIterator<List<int>>? reader;
      bool selected=false;
      try{
        final (start,stream)=await source.open(checkpoint).timeout(Duration(seconds:racing?20:60));
        if(winner.isCompleted)return;
        if(start!=0&&start!=checkpoint)throw StateError('invalid offset');
        final input=StreamIterator(stream);
        reader=input;
        final prefix=BytesBuilder(copy:true);
        final trial=Stopwatch()..start();
        while(prefix.length<(racing?65536:1) && prefix.length<size-start){
          if(!await input.moveNext().timeout(const Duration(seconds:45)))throw StateError('truncated');
          if(winner.isCompleted)return;
          if(start+prefix.length+input.current.length>size)throw StateError('size');
          prefix.add(input.current);
          if(deadline.elapsed>=limit)throw TimeoutException('download');
          if(prefix.length>0&&trial.elapsed>=const Duration(seconds:3))break;
        }
        if(winner.isCompleted)return;
        selected=true;
        winner.complete(index);
        for(int i=0;i<sources.length;i++){
          if(i!=index)sources[i].close();
        }
        final output=await file.open(mode:start==0?FileMode.write:FileMode.append);
        try{
          if(start>0&&await output.length()!=start)throw StateError('invalid checkpoint');
          int received=start+prefix.length;
          await output.writeFrom(prefix.takeBytes());
          saved=received;
          progress(received/size);
          while(await input.moveNext().timeout(const Duration(seconds:45))){
            final chunk=input.current;
            final previous=received;
            received+=chunk.length;
            if(received>size||deadline.elapsed>=limit)throw StateError('size or deadline');
            await output.writeFrom(chunk);
            saved=received;
            if(received*100~/size!=previous*100~/size)progress(received/size);
          }
          if(received!=size)throw StateError('incomplete');
        }finally{await output.close();}
        if((await sha256.bind(file.openRead()).first).toString()!=digest)throw StateError('checksum');
        finished.complete();
      }catch(e,stack){
        failure=e;
        if(selected)finished.completeError(e,stack);
      }finally{
        source.close();
        if(--pending==0&&!winner.isCompleted)winner.complete(-1);
        try{await reader?.cancel();}catch(_){}
      }
    }
    for(int i=0;i<sources.length;i++){unawaited(attempt(i));}
    final index=await winner.future;
    if(index<0){remaining.clear();continue;}
    try{
      await finished.future;
      return;
    }catch(e){
      // If a composite file fails verification, retry this route once
      // from byte zero. Never reuse any more prefixes in this transfer.
      final invalid=e is StateError&&(e.message=='checksum'||e.message=='size or deadline'||
          e.message=='invalid checkpoint');
      final restart=invalid&&checkpoint>0&&resumeEnabled;
      if(invalid)resumeEnabled=false;
      if(!resumeEnabled||saved>=size||e is FileSystemException){
        saved=0;
        if(await file.exists())await file.delete();
      }
      if(e is FileSystemException)rethrow;
      failure=e;
      if(!restart)remaining.removeAt(index);
      if(remaining.isNotEmpty)progress(0);
    }
  }
  if(saved>0&&await file.exists())await file.delete();
  throw failure??const HttpException('download unavailable');
}

bool _checked = false, _showing = false;
Future<void> checkPigUpdate(BuildContext context, {bool silent = false}) async {
  if (_showing || (silent && _checked)) return;
  _checked = true;
  bool encrypted=false;
  var result = _query();
  if (silent && (await result).release == null) return;
  if (!context.mounted || _showing) return;
  _showing = true;
  var busy = false;
  String status = '',validation='';
  double? progress;
  File? cached;
  try {
    await showDialog<void>(context: context, barrierDismissible:false, builder:(ctx) => StatefulBuilder(
      builder:(ctx,change) => FutureBuilder<_Result>(future:result, builder:(_,s) {
        final waiting = s.connectionState != ConnectionState.done;
        final v = waiting ? null : s.data?.release;
        void refresh() => change(() {
          result = _query(encrypted:encrypted);
          status = '';
          cached = null;
        });
        Future<void> install(_Release release) async {
          change(() { busy = true; status = cached==null?Msg.selectingDownload.text:Msg.preparing.text; });
          try {
            final dir = Directory('${(await getTemporaryDirectory()).path}/pig-updates');
            await dir.create(recursive:true);
            final file = cached ?? File('${dir.path}/${release.version}-$_asset');
            if (cached == null) {
              await downloadFastestUpdate(_routes(release,encrypted),file,release.size,release.digest,(p) {
                if (ctx.mounted) change(() {progress=p==0?null:p;
                  status=p==0?Msg.retryDownload.text:Msg.downloading.fmt((p*100).floor());});
              });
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
          } catch (e) {
            status = cached != null ? Msg.installError.text :
                e is FileSystemException ? Msg.updateStorage.text :
                e is StateError && e.message=='checksum' ? Msg.updateHash.text :
                Msg.downloadError.text+' ('+_failure(e)+')';
            cached = null;
          } finally {
            if (ctx.mounted) change(() {busy=false;progress=null;});
          }
        }
        return PopScope(canPop:!busy,child:AlertDialog(
          title: Text(Msg.checkTitle.text), scrollable:true,
          content: Column(crossAxisAlignment:CrossAxisAlignment.start,children:[
            Text(Msg.current.fmt(pigVersion)), const SizedBox(height:12),
            if (!waiting) Text(s.data?.message ?? Msg.checkFailed.text),
            if(!waiting&&(s.data?.failed==true||(!busy&&status.isNotEmpty&&cached==null)))...[
              TextButton(onPressed:busy?null:()async{
                try{if(await launchUrl(Uri.parse(pigReleases),mode:LaunchMode.externalApplication))return;}catch(_){}
                if(ctx.mounted)change(()=>status=pigReleases);
              },child:Text(Msg.releasesPage.text)),
              if(!encrypted)...[
              Text(Msg.dnsHelp.text),
              TextButton(onPressed:busy?null:(){encrypted=true;refresh();},child:Text(Msg.altDns.text)),
              ],
            ],
            if (v!=null) Text(Platform.isWindows ? Msg.restartHint.text : Msg.installHint.text),
            const Divider(),
            Text(Msg.licenseSummary.text),
            Wrap(children:[
              TextButton(onPressed:busy?null:()async{
                change((){busy=true;validation=Msg.validating.text;progress=null;});
                final value=await _verifyLocal(encrypted).timeout(const Duration(seconds:60),onTimeout:()=>Msg.verifyOffline.text);
                if(ctx.mounted)change((){busy=false;validation=value;});
              },child:Text(Msg.verifyLocal.text)),
              TextButton(onPressed:busy?null:()async{
                final license=await rootBundle.loadString('LICENSE.md');
                if(ctx.mounted)showDialog<void>(context:ctx,builder:(d)=>AlertDialog(title:Text(Msg.terms.text),scrollable:true,
                  content:SelectableText(license),actions:[TextButton(onPressed:()=>Navigator.pop(d),child:Text(Msg.close.text))]));
              },child:Text(Msg.terms.text)),
            ]),
            if(validation.isNotEmpty)Text(validation),
            if (status.isNotEmpty) Text(status),
            if (waiting || busy) LinearProgressIndicator(value:progress),
          ]),
          actions:[
            TextButton(onPressed:busy ? null : () => Navigator.pop(ctx),child:Text(Msg.close.text)),
            if (!waiting && v == null) TextButton(onPressed:busy?null:(){encrypted=false;refresh();},child:Text(Msg.again.text)),
            if (v!=null) ElevatedButton(onPressed:busy ? null : ()=>install(v),
              child:Text(cached != null ? Msg.resume.text : Platform.isWindows ? Msg.restart.text : Msg.download.text)),
          ]));
      })));
  } finally { _showing = false; }
}


// Compare the current installation with the matching official release, not
// with a digest supplied by the installed app itself. Never upload local data.
Future<String> _verifyLocal(bool encrypted)async{
  final c=await _client(encrypted);
  try{
    final tag='pigdesk-v$pigVersion';
    final req=await c.getUrl(Uri.https('api.github.com','/repos/$_repo/releases/tags/$tag'));
    req.followRedirects=false;
    final res=await req.close();
    if(res.statusCode!=200)return Msg.verifyOffline.text;
    final row=jsonDecode(await utf8.decoder.bind(res).join());
    if(row['draft']!=false||row['tag_name']!=tag)return Msg.verifyOffline.text;
    final asset=(row['assets'] as List).singleWhere((a)=>a['name']==_asset&&a['state']=='uploaded');
    if(Platform.isAndroid){
      final apk=await const MethodChannel('pigdesk/pair').invokeMethod<String>('localApk');
      if(apk==null||!RegExp(r'^sha256:[0-9a-f]{64}$').hasMatch(asset['digest']??''))return Msg.verifyOffline.text;
      final actual=await sha256.bind(File(apk).openRead()).first;
      return 'sha256:$actual'==asset['digest']?Msg.officialMatch.text:Msg.verifyFailed.text;
    }
    if(!Platform.isWindows)return Msg.verifyOffline.text;
    final expected=RegExp(r'^PigDesk-Manifest-SHA256: ([a-f0-9]{64})\r?$',multiLine:true).firstMatch(row['body']??'')?.group(1);
    if(expected==null)return Msg.verifyOffline.text;
    final dir=File(Platform.resolvedExecutable).parent;
    final file=File('${dir.path}/pigdesk.manifest');
    if(!await file.exists()||await file.length()>2000000)return Msg.verifyFailed.text;
    final bytes=await file.readAsBytes();
    if(sha256.convert(bytes).toString()!=expected)return Msg.verifyFailed.text;
    final manifest=jsonDecode(utf8.decode(bytes)) as Map<String,dynamic>;
    if(manifest['version']!=pigVersion)return Msg.verifyFailed.text;
    final hashes=manifest['files'] as Map<String,dynamic>;
    if(!hashes.keys.toSet().containsAll(['pigdesk.exe','pigdesk.dll','pigdesk.pub','pigupdate.exe','data/app.so']))return Msg.verifyFailed.text;
    for(final e in hashes.entries){
      if(e.key.contains(':')||e.key.contains('\\')||e.key.startsWith('/')||e.key.split('/').contains('..'))return Msg.verifyFailed.text;
      final f=File('${dir.path}/${e.key}');
      if(!await f.exists()||(await sha256.bind(f.openRead()).first).toString()!=e.value)return Msg.verifyFailed.text;
    }
    return Msg.officialMatch.text;
  }catch(_){return Msg.verifyOffline.text;}
  finally{c.close(force:true);}
}
