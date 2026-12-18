"""Keep the upstream wire version separate from the PigDesk product version."""
import os
from flow import once, SETTINGS

COMMON='src/common.rs'
MCON='flutter/lib/mobile/pages/connection_page.dart'
SPEC='flutter/pubspec.yaml'
RC='flutter/windows/runner/Runner.rc'
EXTRA=[COMMON,MCON,SPEC,RC]

def cut(s,a,b,r=''):
    left=s.index(a)
    return s[:left]+r+s[s.index(b,left):]

def release(root,changes,here,mobile,windows,server):
    for name in EXTRA:
        changes[root/name]=(root/name).read_text(encoding='utf8')
    run=int(os.getenv('GITHUB_RUN_NUMBER','0'))
    attempt=int(os.getenv('GITHUB_RUN_ATTEMPT','1'))
    if not (0<=run<=65535 and 0<attempt<100):
        raise ValueError('Build number out of range')
    version=f'0.1.{run}+{attempt}'
    changes[root/SPEC]=once(changes[root/SPEC],'version: 1.4.4+62','version: '+version)
    changes[root/SPEC]=once(changes[root/SPEC],"  path_provider: ^2.1.1","  path_provider: ^2.1.1\n  crypto: ^3.0.3")
    gradle=root/'flutter/android/app/build.gradle'
    changes[gradle]=once(changes[gradle],'versionCode flutterVersionCode.toInteger()',f'versionCode {10000000+run*100+attempt}')
    changes[gradle]=once(changes[gradle],'versionName flutterVersionName',f'versionName "{version}"')
    changes[root/RC]=changes[root/RC].replace('RustDesk Remote Desktop','PigDesk Remote Desktop').replace('"RustDesk"','"PigDesk"')
    changes[root/RC]=cut(changes[root/RC],'#if defined(FLUTTER_VERSION_MAJOR)','VS_VERSION_INFO VERSIONINFO',
        f'#define VERSION_AS_NUMBER 0,1,{run},{attempt}\n#define VERSION_AS_STRING "{version}"\n\n')
    changes[root/COMMON]=cut(changes[root/COMMON],'pub fn check_software_update() {','#[inline]\npub fn get_app_name()',"""pub fn check_software_update() {}
pub fn do_check_software_update() -> hbb_common::ResultType<()> { Ok(()) }

""")
    changes[root/server]=once(changes[root/server],'crate::updater::start_auto_update();','// PigDesk uses manual upgrades only.')
    changes[root/MCON]=cut(once(changes[root/MCON],'Obx(() => _buildUpdateUI(stateGlobal.updateUrl.value)),',''),'  /// UI for software update.', '  /// UI for the remote ID')
    s=changes[root/windows]
    s=cut(s,'    if (!bind.isCustomClient() &&\n        updateUrl.isNotEmpty','    if (systemError.isNotEmpty)')
    s=cut(s,'      } else if (bind.mainIsInstalledLowerVersion()) {','    } else if (isMacOS) {','      }\n')
    changes[root/windows]=s
    for name in [mobile,windows,*SETTINGS]:
        p=root/name
        changes[p]="import '../../pig_update.dart';\n"+changes[p]
    for name in (mobile,windows):
        p=root/name
        changes[p]=once(changes[p],'if (mounted) resumePigDesk(context);',"""if (mounted) {
        resumePigDesk(context);
        if (mainGetLocalBoolOptionSync(kOptionEnableCheckUpdate)) {
          checkPigUpdate(context, silent: true);
        }
      }""")
    changes[root/mobile]="import '../../consts.dart';\n"+changes[root/mobile]
    d,m=[root/name for name in SETTINGS]
    s=cut(changes[d],'    final showAutoUpdate =','    final children = <Widget>[')
    s=cut(s,'        if (showAutoUpdate)','        if (isWindows && !bind.isOutgoingOnly())')
    s=once(s,'final version = await bind.mainGetVersion();','const version = pigVersion;')
    s=once(s,"translate('About RustDesk')","'关于 PigDesk'")
    s=once(s,"launchUrlString('https://rustdesk.com');","launchUrlString(pigReleases);")
    changes[d]=once(s,"              SelectionArea(\n                  child: Text('${translate('Build Date')}","""              TextButton(onPressed: () => checkPigUpdate(context), child: const Text('检查 PigDesk 更新')),
              SelectionArea(
                  child: Text('${translate('Build Date')}""")
    s=cut(changes[m],"            SettingsTile(\n                onPressed: (context) async {\n                  await launchUrl(Uri.parse(url));","            SettingsTile(\n                title: Text(translate(\"Build Date\"))","""            SettingsTile(
                title: const Text('PigDesk $pigVersion'),
                value: const Text('检查更新'),
                leading: const Icon(Icons.system_update),
                onPressed: (context) => checkPigUpdate(context)),
""")
    s=cut(s,"      title: Text(translate('About RustDesk'))","      actions: [],","""      title: const Text('关于 PigDesk'),
      content: TextButton(onPressed: () => checkPigUpdate(context),
          child: const Text('PigDesk $pigVersion · 检查更新')),
""")
    changes[m]=s.replace("const url = 'https://rustdesk.com/';","const url = pigReleases;")
    changes[root/'flutter/lib/pig_update.dart']=once((here/'pig_update.dart').read_text(encoding='utf8'),'@VERSION@',version)
