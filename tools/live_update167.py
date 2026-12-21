from pathlib import Path
import subprocess, shutil, sys
client=Path('client')
src=(client/'lib/pig_update.dart').read_text(encoding='utf8')
src=src.replace("const pigVersion = '0.1.167';","const pigVersion = '0.1.165';")
if sys.platform!='win32':
    src=src.replace("final _asset = Platform.isAndroid ?", "final _asset = true ?")
# Use the same private query and route factories. Only change the installed
# version and package selection in a temporary copy outside the app.
src+='''
Future<void> livePackage167()async{
  final v=(await _query()).release;
  if(v==null||v.version!='0.1.166')throw StateError('release discovery');
  final dir=await Directory.systemTemp.createTemp();
  try{
    final out=File('${dir.path}/$_asset');
    await downloadFastestUpdate(_routes(v,false),out,v.size,v.digest,(_){});
    if(await out.length()!=v.size)throw StateError('size');
    print('LIVE167 $_asset ${v.version} ${v.size} ${v.digest}');
  }finally{await dir.delete(recursive:true);}
}
'''
lib=client/'lib/update_live167.dart'
test=client/'test/update_live167_test.dart'
try:
    lib.write_text(src,encoding='utf8')
    test.write_text('''
import 'package:flutter_test/flutter_test.dart';
import 'package:pigdesk/update_live167.dart';
void main(){
  test('live package check and transfer',livePackage167,timeout:const Timeout(Duration(minutes:6)));
}
''',encoding='utf8')
    subprocess.run([shutil.which('flutter'),'test','--reporter','expanded',str(Path('test')/test.name)],cwd=client,check=True)
finally:
    lib.unlink(missing_ok=True)
    test.unlink(missing_ok=True)
