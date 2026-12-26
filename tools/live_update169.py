from pathlib import Path
import subprocess, shutil, sys
client=Path('client')
src=(client/'lib/pig_update.dart').read_text(encoding='utf8')
src=src.replace("const pigVersion = '0.1.169';","const pigVersion = '0.1.167';")
if sys.platform!='win32':
    src=src.replace("final _asset = Platform.isAndroid ?", "final _asset = true ?")
# Use the same private query and route factories. Only change the installed
# version and package selection in a temporary copy outside the app.
src+='''
Future<void> livePackage169()async{
  final v=(await _query()).release;
  if(v==null||v.version!='0.1.168')throw StateError('release discovery');
  final dir=await Directory.systemTemp.createTemp();
  try{
    final out=File('${dir.path}/$_asset');
    await downloadFastestUpdate(_routes(v,false),out,v.size,v.digest,(_){});
    if(await out.length()!=v.size)throw StateError('size');
    // Interrupt a genuine public transfer, then let a fresh official
    // connection request the suffix. A full 200 fallback is safe too.
    var cut=false;
    int requested=0,resumed=0;
    Stream<List<int>> drop(Stream<List<int>> input)async*{
      int received=0;
      await for(final chunk in input){
        yield chunk;
        received+=chunk.length;
        if(received>=2097152){cut=true;throw const HttpException('injected disconnect');}
      }
    }
    UpdateSource trial(){
      final source=_source(v,false);
      return UpdateSource.ranged((offset)async{
        final (start,body)=await source.open(offset);
        requested=offset;
        resumed=start;
        return (start,cut?body:drop(body));
      },source.close);
    }
    await downloadFastestUpdate([trial],out,v.size,v.digest,(_){});
    if(!cut||requested<2097152||await out.length()!=v.size)throw StateError('recovery');
    print('LIVE169 interrupted $_asset requested=$requested resumed=$resumed sha256=ok');
    print('LIVE169 $_asset ${v.version} ${v.size} ${v.digest}');
  }finally{await dir.delete(recursive:true);}
}
'''
lib=client/'lib/update_live169.dart'
test=client/'test/update_live169_test.dart'
try:
    lib.write_text(src,encoding='utf8')
    test.write_text('''
import 'package:flutter_test/flutter_test.dart';
import 'package:pigdesk/update_live169.dart';
void main(){
  test('live package check and transfer',livePackage169,timeout:const Timeout(Duration(minutes:6)));
}
''',encoding='utf8')
    subprocess.run([shutil.which('flutter'),'test','--reporter','expanded',str(Path('test')/test.name)],cwd=client,check=True)
finally:
    lib.unlink(missing_ok=True)
    test.unlink(missing_ok=True)
