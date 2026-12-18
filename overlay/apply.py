from desktop import desktop
"""Apply only to an unmodified RustDesk 1.4.4 checkout."""
from release import release
from pathlib import Path
import sys
from flow import tabs, TABS, account, SETTINGS, flow, IO, CONN, ACTIVITY

HERE = Path(__file__).resolve().parent
DART = 'flutter/lib/'
MOBILE = DART + 'mobile/pages/home_page.dart'
WINDOWS = DART + 'desktop/pages/desktop_home_page.dart'
SERVER = 'src/rendezvous_mediator.rs'
OUT = DART + 'pigdesk.dart'
MANIFEST = 'flutter/android/app/src/main/AndroidManifest.xml'
GRADLE = "flutter/android/app/build.gradle"
CLIENT = 'src/client.rs'
EDITS = {
    CLIENT: ('let mut skip_beginning = 0;', 'let mut skip_beginning = 0;\n        let mut pigdesk_last_paint: Option<std::time::Instant> = None;'),
    GRADLE: ('applicationId "com.carriez.flutter_hbb"', 'applicationId "io.github.shaxiaozhu.pigdesk"'),
    MANIFEST: ('android:label="RustDesk"', 'android:allowBackup="false" android:label="PigDesk"'),
    MOBILE: ('actions: _pages.elementAt(_selectedIndex).appBarActions,',
             'actions: [const PigDeskButton(), ..._pages.elementAt(_selectedIndex).appBarActions],'),
    WINDOWS: ('      child: ConnectionPage(),',
              '      child: Column(children: [const PigDeskButton(), Expanded(child: ConnectionPage())]),'),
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
        if name == SERVER:
            # A temporary port conflict must not disable reception indefinitely.
            wait = """                    loop {
                        if port != get_direct_port() {
                            break;
                        }
                        sleep(1.).await;
                    }"""
            if changed.count(wait) != 1:
                raise ValueError('direct listener retry drift')
            changed = changed.replace(wait, '                    sleep(2.).await;')
        if name == CLIENT:
            start = '                                    video_callback('
            end = '\n                                    );'
            if changed.count(start) != 1:
                raise ValueError('video callback drift')
            left = changed.index(start)
            right = changed.index(end, left) + len(end)
            call = changed[left:right]
            changed = changed[:left] + '''                                    let paint = !cfg!(target_os = "android") || is_view_camera ||
                                        pigdesk_last_paint.map_or(true, |last| {
                                            pigdesk_present(video_queue.read().unwrap().len(), last.elapsed())
                                        });
                                    if paint {
                                        pigdesk_last_paint = Some(std::time::Instant::now());
''' + '\n'.join('    ' + line for line in call.splitlines()) + '\n                                    }' + changed[right:]
            changed += '\n' + (HERE / 'presentation.rs').read_text(encoding='utf-8')
        if name.endswith('.dart'):
            changed = "import '../../pigdesk.dart';\n" + changed
        changes[path] = flow(name,changed)
    changes[root/TABS]=tabs((root/TABS).read_text(encoding='utf-8'))
    for name in SETTINGS:
        changes[root/name]=account(name,(root/name).read_text(encoding='utf-8'))
    for name in [IO,CONN,ACTIVITY]:
        path=root/name
        changes[path]=flow(name,path.read_text(encoding='utf-8'))
    changes[(root/ACTIVITY).with_name("PigVault.kt")]=(HERE/"vault.kt").read_text(encoding="utf-8")
    if (root / OUT).exists():
        raise FileExistsError(OUT)
    changes[root / OUT] = (HERE / 'pigdesk.dart').read_text(encoding='utf-8')
    release(root,changes,HERE,MOBILE,WINDOWS,SERVER)
    desktop(root,changes,HERE,WINDOWS,MANIFEST)
    for path, content in changes.items():
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding='utf-8')

if __name__ == '__main__':
    apply(Path(sys.argv[1]))
