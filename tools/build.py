"""Generate native project scaffolding from the pinned Flutter SDK."""
from pathlib import Path
import os,sys,re,subprocess,shutil,zipfile,hashlib

win=sys.platform=='win32'
platform='windows' if win else 'android'
version=os.environ['VERSION']
assert re.fullmatch(r'0\.1\.\d{1,5}',version)
build=10000000+int(version.split('.')[2].split('+')[0])*100+1
def run(*args,cwd='.'):
    print(">", *args, flush=True)
    subprocess.run([shutil.which(str(args[0])) or str(args[0]),*map(str,args[1:])],cwd=cwd,check=True)
def save(p,s):
    p.parent.mkdir(parents=True,exist_ok=True)
    p.write_text(s,encoding='utf8')
def edit(p,old,new):
    s=p.read_text(encoding='utf8')
    assert old in s,old
    save(p,s.replace(old,new,1))
root=Path('client')
out=Path('bundle')
out.mkdir(exist_ok=True)
run('flutter','create','--no-pub','--platforms='+platform,'--org','io.github.shaxiaozhu','--project-name','pigdesk',root)
save(root/'pubspec.yaml',f"""name: pigdesk
version: {version}
environment:
  sdk: '>=3.4.0 <4.0.0'
dependencies:
  flutter_localizations:
    sdk: flutter
  flutter:
    sdk: flutter
  image: 4.5.4
  file_picker: 8.3.7
  crypto: 3.0.6
  ffi: 2.1.3
  path_provider: 2.1.5
  url_launcher: 6.3.1
  qr_flutter: 4.1.0
  mobile_scanner: 5.2.3
dev_dependencies:
  flutter_test:
    sdk: flutter
flutter:
  uses-material-design: true
  assets:
    - branding/PigDesk.png
""")
brand=Path('branding')
(root/'branding').mkdir(exist_ok=True)
shutil.copy2(brand/'PigDesk.png',root/'branding/PigDesk.png')
for p in Path('app').glob('*.dart'):
    save(root/'lib'/('main.dart' if p.name=='pigdesk.dart' else p.name),p.read_text(encoding='utf8').replace('@VERSION@',version))
save(root/'analysis_options.yaml','analyzer:\n  errors:\n    deprecated_member_use: ignore\n')
shutil.rmtree(root/'test',ignore_errors=True)
save(root/'test/smoke_test.dart',Path('tools/smoke_test.dart').read_text(encoding='utf8'))
run('flutter','pub','get',cwd=root)
run('dart','analyze','--no-fatal-warnings','lib',cwd=root)
run('flutter','test',cwd=root)
if win:
    runner=root/'windows/runner'
    shutil.copy2(brand/'app_icon.ico',runner/'resources/app_icon.ico')
    shutil.copy2('app/codec.cpp',runner/'codec.cpp')
    cm=runner/'CMakeLists.txt'
    save(cm,cm.read_text()+"""
target_sources(${BINARY_NAME} PRIVATE "codec.cpp")
set_source_files_properties(codec.cpp PROPERTIES COMPILE_OPTIONS "/WX-;/std:c++17")
""")
    f=runner/'flutter_window.cpp' 
    edit(f,'#include "flutter_window.h"','#include "flutter_window.h"\n#include <windows.h>\n'+Path('app/tray.inc').read_text().replace('pigMainWindow = false','pigMainWindow = true'))
    edit(f,'// Give Flutter','if (PigTray(hwnd,message,wparam,lparam)) return 0;\n  // Give Flutter')
    edit(runner/'main.cpp','L"pigdesk"','L"PigDesk"')
    os.environ.update(CGO_ENABLED="1",CC="gcc")
    run('go','test','-mod=mod','./mesh','./native','./updater')
    run('go','build','-mod=mod','-trimpath','-buildmode=c-shared','-o','pigdesk.dll','./native')
    run('go','build','-mod=mod','-trimpath','-ldflags=-H=windowsgui','-o','pigupdate.exe','./updater')
    run('flutter','build','windows','--release',cwd=root)
    dist=root/'build/windows/x64/runner/Release'
    for f in ['pigdesk.dll','pigupdate.exe']:shutil.copy2(f,dist)
    artifact=out/'PigDesk-windows-x64.zip'
    with zipfile.ZipFile(artifact,'w',zipfile.ZIP_DEFLATED) as z:
        for p in sorted(dist.rglob('*')):
            if p.is_file() and p.suffix.lower() not in ('.pdb','.lib','.exp'):z.write(p,p.relative_to(dist))
    with zipfile.ZipFile(artifact) as z:
        assert z.read('data/flutter_assets/branding/PigDesk.png')==(brand/'PigDesk.png').read_bytes()
        assert not z.testzip() and {'pigdesk.exe','pigupdate.exe','pigdesk.dll','data/app.so','flutter_windows.dll'}<=set(z.namelist())
else:
    run('go','test','-mod=mod','./mesh')
    run('bash','build-native.sh','android-arm64')
    a=root/'android/app'
    main=a/'src/main'
    for density in ['mdpi','hdpi','xhdpi','xxhdpi','xxxhdpi']:
        dest=main/'res'/('mipmap-'+density)/'ic_launcher.png'
        dest.parent.mkdir(parents=True,exist_ok=True)
        shutil.copy2(brand/(density+'.png'),dest)
    libs=main/'jniLibs/arm64-v8a'
    libs.mkdir(parents=True,exist_ok=True)
    shutil.copy2('out/libpigdesk.so',libs)
    kt=next((main/'kotlin').rglob('MainActivity.kt'))
    save(kt,'''package io.github.shaxiaozhu.pigdesk
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
class MainActivity : FlutterActivity() {
    private var video:PigVideo?=null
    override fun cleanUpFlutterEngine(flutterEngine: FlutterEngine) {
        video?.close()
        super.cleanUpFlutterEngine(flutterEngine)
    }
    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        video=PigVideo(flutterEngine)
        installPigVault(this, flutterEngine.dartExecutor.binaryMessenger)
    }
}
''')
    shutil.copy2('app/Video.kt',kt.with_name('Video.kt'))
    shutil.copy2('app/vault.kt',kt.with_name('Vault.kt'))
    m=main/'AndroidManifest.xml'
    edit(m,'<application','''<uses-permission android:name="android.permission.INTERNET" />
    <uses-permission android:name="android.permission.ACCESS_NETWORK_STATE" />
    <uses-permission android:name="android.permission.CAMERA" />
    <uses-feature android:name="android.hardware.camera" android:required="false" />
    <uses-permission android:name="android.permission.REQUEST_INSTALL_PACKAGES" />
    <application android:allowBackup="false"''')
    edit(m,'android:label="pigdesk"','android:label="PigDesk"')
    edit(m,'</application>','''<provider android:name="io.github.shaxiaozhu.pigdesk.PigUpdateProvider" android:authorities="$APPID.pigupdates" android:exported="false" android:grantUriPermissions="true">
            <meta-data android:name="android.support.FILE_PROVIDER_PATHS" android:resource="@xml/pig_updates"/>
        </provider>
    </application>'''.replace('$APPID','$'+'{applicationId}'))
    save(main/'res/xml/pig_updates.xml','<paths><cache-path name="updates" path="pig-updates/" /></paths>')
    gradle=next(a.glob('build.gradle*'))
    s=gradle.read_text()
    s,n=re.subn(r'applicationId\s*=?\s*"io.github.shaxiaozhu.pigdesk"', 'applicationId = "io.github.shaxiaozhu.pigdesk.directory"',s)
    assert n==1
    s=re.sub(r'minSdk(?:Version)?\s*=?\s*flutter.minSdkVersion','minSdk = 24',s)
    s=re.sub(r'ndkVersion\s*=?\s*flutter.ndkVersion','ndkVersion = "27.2.12479018"',s)
    save(gradle,s)
    run('flutter','build','apk','--release','--target-platform','android-arm64','--build-number='+str(build),'--build-name='+version,cwd=root)
    artifact=out/'PigDesk.apk'
    shutil.copy2(root/'build/app/outputs/flutter-apk/app-release.apk',artifact)
    with zipfile.ZipFile(artifact) as z:
        assert z.read('assets/flutter_assets/branding/PigDesk.png')==(brand/'PigDesk.png').read_bytes()
        assert not z.testzip() and {'lib/arm64-v8a/'+x for x in ['libpigdesk.so','libapp.so','libflutter.so']}<=set(z.namelist())
digest=hashlib.sha256(artifact.read_bytes()).hexdigest()
with open(os.environ['GITHUB_OUTPUT'],'a') as f:
    print('digest='+digest,file=f)
print(artifact.name,digest)

