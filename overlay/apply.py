"""Apply only to an unmodified RustDesk 1.4.4 checkout."""
from pathlib import Path
import sys

HERE = Path(__file__).resolve().parent
DART = 'flutter/lib/'
MOBILE = DART + 'mobile/pages/home_page.dart'
WINDOWS = DART + 'desktop/pages/desktop_home_page.dart'
SERVER = 'src/rendezvous_mediator.rs'
OUT = DART + 'pigdesk.dart'
MANIFEST = 'flutter/android/app/src/main/AndroidManifest.xml'
GRADLE = "flutter/android/app/build.gradle"
EDITS = {
    GRADLE: ('applicationId "com.carriez.flutter_hbb"', 'applicationId "io.github.shaxiaozhu.pigdesk"'),
    MANIFEST: ('android:label="RustDesk"', 'android:allowBackup="false" android:label="PigDesk"'),
    MOBILE: ('actions: _pages.elementAt(_selectedIndex).appBarActions,',
             'actions: [const PigDeskButton(), ..._pages.elementAt(_selectedIndex).appBarActions],'),
    WINDOWS: ('        buildLeftPane(context),',
              '        const PigDeskButton(),\n        buildLeftPane(context),'),
    SERVER: ('match hbb_common::tcp::listen_any(port as _).await {',
             'match tokio::net::TcpListener::bind((std::net::Ipv4Addr::LOCALHOST, port as u16)).await {'),
}

def apply(root):
    changes = {}
    for name, (before, after) in EDITS.items():
        path = root / name
        source = path.read_text(encoding='utf-8')
        if source.count(before) != 1:
            raise ValueError(f'Unexpected upstream source: {name}')
        changed = source.replace(before, after)
        if name.endswith('.dart'):
            changed = "import '../../pigdesk.dart';\n" + changed
        changes[path] = changed
    if (root / OUT).exists():
        raise FileExistsError(OUT)
    changes[root / OUT] = (HERE / 'pigdesk.dart').read_text(encoding='utf-8')
    for path, content in changes.items():
        path.write_text(content, encoding='utf-8')

if __name__ == '__main__':
    apply(Path(sys.argv[1]))
