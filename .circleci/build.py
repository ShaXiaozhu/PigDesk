"""Private CI builds. No publishing credentials or API keys needed."""
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import zipfile

ROOT = Path(__file__).resolve().parents[1]
UP = ROOT / 'upstream'
APP = UP / 'flutter'
WIN = os.name == 'nt'
TOOLS = Path('C:/pigtools') if WIN else ROOT / 'tools'
VCPKG = TOOLS / 'vcpkg'
SDK = TOOLS / 'flutter'
REV = '7d06de00fb29fcc2cfc93a722a1fe506923b1f74'
VREV = '120deac3062162151622ca4860575a33844ba10b'
OUT = ROOT / 'bundle'

def run(*args, cwd=ROOT, **extra):
    print('>', *args, flush=True)
    subprocess.run([shutil.which(str(args[0])) or str(args[0]), *map(str,args[1:])],
                   check=True, cwd=cwd, env={**os.environ, **extra})

def checkout(path, repo, rev):
    run('git','init',path)
    depth=[] if WIN and path==VCPKG else ['--depth=1']
    run('git','fetch','--no-tags',*depth,'https://github.com/'+repo+'.git',rev,cwd=path)
    run('git','checkout','--detach','FETCH_HEAD',cwd=path)

PHASE=os.getenv('PIG_PHASE','all')
STAGE=ROOT/'stage'
def prepare():
    TOOLS.mkdir(exist_ok=True)
    if PHASE=='tools':
        return
    checkout(UP,'rustdesk/rustdesk',REV)
    run('git','submodule','update','--init','--recursive',cwd=UP)
    if PHASE=='package':
        media()
        os.environ['VCPKG_DEFAULT_TRIPLET']='x64-windows-static'
        shutil.unpack_archive(STAGE/'media.zip',VCPKG)
        verify_media()
        os.environ['PATH']=str(STAGE)+os.pathsep+os.environ['PATH']
        shutil.copy2(STAGE/'pigdesk.dll',ROOT)
    else:
        media()
    if PHASE=='media':
        return
    flutter()

def media():
    checkout(VCPKG,'microsoft/vcpkg',VREV)
    if WIN:
        os.environ['VCPKG_DEFAULT_TRIPLET']='x64-windows-static'
        for pkg in json.loads((UP/'vcpkg.json').read_text())['overrides']:
            name=pkg['name']
            versions=json.loads((VCPKG/'versions'/(name[0]+'-')/(name+'.json')).read_text())['versions']
            tree=next(row['git-tree'] for row in versions if pkg['version'] in row.values())
            run('git','cat-file','-e',tree+'^{tree}',cwd=VCPKG)
    run(VCPKG/('bootstrap-vcpkg.bat' if WIN else 'bootstrap-vcpkg.sh'),'-disableMetrics',cwd=VCPKG)

def flutter():
    run('git','clone','--depth=1','--branch','3.24.5','https://github.com/flutter/flutter.git',SDK)
    run('git','apply','--ignore-space-change',UP/'.github/patches/flutter_3.24.4_dropdown_menu_enableFilter.diff',cwd=SDK)
    if WIN:
        vs=SDK/'packages/flutter_tools/lib/src/windows/visual_studio.dart'
        src=vs.read_text(encoding='utf8')
        gen="17 => 'Visual Studio 17 2022',"
        if gen not in src: raise RuntimeError('Flutter VS generator drift')
        vs.write_text(src.replace(gen,"18 => 'Visual Studio 18 2026',\n      "+gen),encoding='utf8')
    run(sys.executable,'overlay/apply.py',UP)
    run('flutter','config','--no-analytics',cwd=APP)
    run('flutter','pub','get',cwd=APP)
    for f in ['lib/pigdesk.dart','lib/pig_update.dart']:
        run('dart','analyze',f,cwd=APP)
    if PHASE!='package':
        bindings()
    run('flutter_rust_bridge_codegen','--rust-input','./src/flutter_ffi.rs','--dart-output','./flutter/lib/generated_bridge.dart','--c-output','./flutter/macos/Runner/bridge_generated.h',cwd=UP)

def bindings():
    UP.mkdir(exist_ok=True)
    run('cargo','install','cargo-expand','--version','1.0.95','--locked',cwd=UP)
    run('cargo','install','flutter_rust_bridge_codegen','--version','1.80.1','--features','uuid','--locked',cwd=UP)

def network():
    run("gofmt","-w","updater/main_windows.go")
    run("go","test","-mod=mod","./updater")
    run("go","build","-mod=mod","-trimpath","-ldflags=-H=windowsgui","-o",STAGE/"pigupdate.exe","./updater")
    run('go','test','-mod=mod','./mesh','./native',CGO_ENABLED='1',CC='gcc')
    run('go','build','-mod=mod','-trimpath','-buildmode=c-shared','-o','pigdesk.dll','./native',CGO_ENABLED='1',CC='gcc')

def verify_media():
    inc=VCPKG/'installed/x64-windows-static/include/libavutil/pixfmt.h'
    if not inc.is_file():
        raise FileNotFoundError(inc)

def build_media():
    # The pinned manifest lists desktop FFmpeg as a host dependency.
    os.environ['VCPKG_DEFAULT_HOST_TRIPLET']='x64-windows-static'
    proc=subprocess.Popen([str(VCPKG/'vcpkg.exe'),'install','--triplet','x64-windows-static','--host-triplet','x64-windows-static','--x-install-root='+str(VCPKG/'installed')],cwd=UP,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,text=True,encoding='utf8',errors='replace')
    errors=[]
    for line in proc.stdout:
        print(line,end='',flush=True)
        if any(x in line.lower() for x in ['error:', 'failed', 'could not','unable to']): errors.append(line.strip())
    if proc.wait():
        print('\n'.join(errors[-12:]),flush=True)
        sys.exit(1)

def windows():
    STAGE.mkdir(exist_ok=True)
    if PHASE=='tools':
        bindings()
        network()
        for exe in ['cargo-expand.exe','flutter_rust_bridge_codegen.exe']:
            shutil.copy2(shutil.which(exe),STAGE)
        shutil.copy2(ROOT/'pigdesk.dll',STAGE)
        sys.exit(0)
    if PHASE=='media':
        build_media()
        verify_media()
        shutil.make_archive(str(STAGE/'media'),'zip',VCPKG,'installed')
        sys.exit(0)
    if PHASE!='package':
        raise ValueError('missing Windows phase')
    run(sys.executable,'-m','unittest','test_package_windows')
    run(sys.executable,'package_windows.py',UP)
    return OUT/'PigDesk-windows-x64.zip'

def android():
    ndk = Path(os.environ['ANDROID_NDK_HOME'])
    tool = ndk/'toolchains/llvm/prebuilt/linux-x86_64'
    run('bash','build-native.sh','android-arm64')
    run('go','test','-mod=mod','./mesh')
    run('bash','overlay/test-flutter.sh')
    run('rustup','target','add','aarch64-linux-android')
    run('cargo','install','cargo-ndk','--version','3.1.2','--locked',cwd=UP)
    run('bash','flutter/build_android_deps.sh','arm64-v8a',cwd=UP)
    run('bash','flutter/ndk_arm64.sh',cwd=UP,
        BINDGEN_EXTRA_CLANG_ARGS_aarch64_linux_android=f'--sysroot={tool}/sysroot --target=aarch64-linux-android21')
    libs = APP/'android/app/src/main/jniLibs/arm64-v8a'
    libs.mkdir(parents=True,exist_ok=True)
    for src in (ROOT/'out/libpigdesk.so',UP/'target/aarch64-linux-android/release/liblibrustdesk.so',tool/'sysroot/usr/lib/aarch64-linux-android/libc++_shared.so'):
        # Cargo adds lib to the crate name librustdesk. Android loads rustdesk.
        target = 'librustdesk.so' if src.name == 'liblibrustdesk.so' else src.name
        shutil.copy2(src,libs/target)
    props=APP/'android/gradle.properties'
    text=props.read_text()
    if 'org.gradle.jvmargs=-Xmx1024M' not in text:
        raise RuntimeError('Unexpected upstream Gradle memory settings')
    props.write_text(text.replace('org.gradle.jvmargs=-Xmx1024M',
        'org.gradle.jvmargs=-Xmx5120m -XX:MaxMetaspaceSize=1024m -Dfile.encoding=UTF-8')+
        '\norg.gradle.workers.max=2\norg.gradle.parallel=false\n')
    gradle=APP/'android/app/build.gradle'
    src=gradle.read_text().replace('signingConfigs.release','signingConfigs.debug').replace('applicationId "io.github.shaxiaozhu.pigdesk"','applicationId "io.github.shaxiaozhu.pigdesk.directory"')
    if 'applicationId "io.github.shaxiaozhu.pigdesk.directory"' not in src:
        raise ValueError('Wrong application ID')
    gradle.write_text(src)
    run('flutter','build','apk','--release','--target-platform','android-arm64','--split-per-abi',cwd=APP)
    apk=OUT/'PigDesk-Directory.apk'
    shutil.copy2(APP/'build/app/outputs/flutter-apk/app-arm64-v8a-release.apk',apk)
    with zipfile.ZipFile(apk) as z:
        verify_android_libs(z,(APP/'lib/models/native_model.dart').read_text())
        if z.testzip(): raise ValueError('APK CRC')
    run(Path(os.environ['ANDROID_HOME'])/'build-tools/34.0.0/apksigner','verify',apk)
    return apk

def verify_android_libs(z, loader):
    if "DynamicLibrary.open('librustdesk.so')" not in loader:
        raise ValueError('Check upstream Android library loader')
    prefix='lib/arm64-v8a/'
    if prefix+'liblibrustdesk.so' in z.namelist():
        raise ValueError('Incorrect Cargo library name in APK')
    for lib in ['libpigdesk.so','librustdesk.so','libapp.so','libflutter.so','libc++_shared.so']:
        with z.open(prefix+lib) as stream:
            header=stream.read(20)
        if header[:6]!=b'\x7fELF\x02\x01' or header[16:20]!=b'\x03\x00\xb7\x00':
            raise ValueError('Not an ARM64 shared library: '+lib)
        print('Verified Android arm64',lib)

if __name__=='__main__':
    number=int(os.environ['PIG_PIPELINE']) + 6  # pipeline 11 shipped 0.1.17
    os.environ.update(GITHUB_RUN_NUMBER=str(number),GITHUB_RUN_ATTEMPT='1',
        VCPKG_ROOT=str(VCPKG),VCPKG_BINARY_SOURCES='clear',FLUTTER_ROOT=str(SDK),
        PATH=str(SDK/'bin')+os.pathsep+os.environ['PATH'],CARGO_PROFILE_RELEASE_DEBUG='0',
        CARGO_INCREMENTAL='0',CARGO_PROFILE_RELEASE_LTO='false',CARGO_PROFILE_RELEASE_CODEGEN_UNITS='16')
    OUT.mkdir(exist_ok=True)
    prepare()
    file=windows() if WIN else android()
    digest=hashlib.sha256(file.read_bytes()).hexdigest()
    summary=f'{digest}  {file.name}\n'
    print('PigDesk',f'0.1.{number}+1',os.environ['CIRCLE_SHA1'],file.stat().st_size,summary)
    (OUT/(file.name+'.sha256')).write_text(summary)
